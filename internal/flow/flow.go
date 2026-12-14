// Package flow 编排「兑换并配置」流程，逐步向前端发事件。
// 客户端由本包配置文件决定（wb / dsh），不由用户选择；mode 决定做哪些步骤（v0.3）：
//   - new：1 连接 → 2 注册或登录 → 3 兑换 →（8 下载安装，仅未安装时）→ 4 密钥 → 5 模型 → 6 写配置 → 7 保存
//   - redeemagain（复购）：1 → 2 → 3，只兑换不写配置；兑换后做一次只读配置体检
//   - fixconfig（重新配置）：1 → 2 →（8）→ 4 → 5 → 6 → 7，不消耗兑换码
//
// 步骤编号沿用旧版（前端按编号归并显示节点），8 是 v0.3 新增的独立安装步骤，执行时排在 3 之后、4 之前。
package flow

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"runwu-newbie-gui/internal/api"
	"runwu-newbie-gui/internal/clients"
	"runwu-newbie-gui/internal/installer"
	"runwu-newbie-gui/internal/remoteconfig"
	"runwu-newbie-gui/internal/state"
)

// Emitter 向前端发事件的接口（app.go 用 Wails runtime 实现）。
type Emitter interface {
	Step(step int, st string, detail string)
	ClientState(txt, chip, chipKind string)
	DownloadProgress(pct float64, label string)
	// Error 结构化错误，见 ErrInfo。
	Error(e ErrInfo)
	Done(kind string, amountUSD float64, clientName string)
	// ConfirmRunning 客户端窗口开着时弹确认框（取消 / 我自己关闭 / 帮我关闭并继续），
	// 阻塞到客户端窗口已关闭（返回 true）或用户取消（返回 false）。
	ConfirmRunning(name string) bool
	// RequestPassword 弹出密码输入框（自动登录失败时的人工兜底）。
	// 返回用户输入的密码；空串表示用户取消。
	RequestPassword(reason, maskedPhone string) string
	// Log 写日志到本地文件（供排查问题，用户不可见）。
	Log(line string)
}

// Deps 依赖集合。
type Deps struct {
	API     *api.Client
	Clients *clients.Manager
	Remote  func() (*remoteconfig.Config, error)
	Em      Emitter
	// ClientID 本包固定的客户端（wb / dsh），由配置文件决定。
	ClientID clients.ID

	// credited 本次运行兑换是否已到账（Run 内部维护，出错事件据此告诉用户额度有没有受影响）。
	credited bool
	mode     string
	limited  bool // 登录 / 注册撞上服务器限流
}

// ErrInfo 出错事件。
type ErrInfo struct {
	Step int `json:"step"`
	// Kind 供前端选择面板与按钮：
	// net / limited / auth / exists / register / code / token / models / install / av / config / cancel
	Kind    string `json:"kind"`
	Title   string `json:"title"`
	Message string `json:"message"` // 细节原因（前端以小字展示）
	Copy    string `json:"copy"`    // 附带文本（如手动下载地址）
	// Credited 本次兑换已到账（true 时前端显示"额度已到账，不会丢"，否则"没有任何变化"）
	Credited bool   `json:"credited"`
	Mode     string `json:"mode"`
}

// Result 流程成功后的汇总数据（前端完成页用）。
// 金额同时保留 USD（兼容旧字段）与原始 quota（前端按服务端展示规则格式化）。
type Result struct {
	AmountUSD    float64  // 本次兑换到账（fixconfig 为 0）
	Balance      float64  // 兑换后余额
	Used         float64  // 累计已使用
	AmountQuota  float64  // 本次兑换到账（原始 quota）
	BalanceQuota float64  // 兑换后余额（原始 quota）
	UsedQuota    float64  // 累计已使用（原始 quota）
	SK           string   // API 密钥
	Models       []string // 支持模型（第一个为默认）
	ClientID     string
	Client       string
	Installed    bool   // 是否为本次新装
	Password     string // 本机保存的密码（仅存内存，完成页不展示）
	Phone        string
	Reused       bool   // 令牌是否复用
	Mode         string // 本次流程模式（new / redeemagain / fixconfig）
	// Check 复购后的配置体检结论（clients.Check*）；其它模式为空
	Check string
}

// 运行模式
const (
	// ModeNew 新用户：注册（或登录）→ 兑换 → 配置
	ModeNew = "new"
	// ModeRedeemAgain 复购：自动登录（失败可人工输密码）→ 兑换。不写配置、不检查客户端是否在运行，
	// 兑换后只读体检一次客户端配置（Result.Check），不一致由前端引导走 fixconfig。
	ModeRedeemAgain = "redeemagain"
	// ModeFixConfig 只修复配置：登录 → 复用账号令牌 → 重写客户端配置。
	// 不验证、不消耗兑换码；用于「兑换成功但配置写入失败」等场景的自助恢复。
	ModeFixConfig = "fixconfig"
)

// reAlready 注册被拒时判断是否「手机号已存在」类错误。
var reAlready = regexp.MustCompile(`(?i)已存在|已注册|重复|exist`)

func alreadyRegistered(msg string) bool { return msg == "" || reAlready.MatchString(msg) }

// normalizeCode 兑换码原样提交，只去掉复制时带进来的空白（空格、全角空格、换行、制表符）。
// 不改大小写、不删其它字符：用户输入什么就提交什么。
func normalizeCode(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r', '　':
			return -1
		}
		return r
	}, s)
}

// ApplyRecommended 按远端「推荐模型」整理模型列表（过滤 + 按推荐顺序，第一个为默认）；
// 白名单为空或全部过滤光时原样返回。欢迎页展示用，与写入客户端的顺序一致。
func ApplyRecommended(models, allowed []string) []string {
	if len(allowed) == 0 {
		return models
	}
	if f := filterRecommended(models, allowed); len(f) > 0 {
		return f
	}
	return models
}

// filterRecommended 按"推荐模型"白名单过滤，并按白名单顺序排列（第一个即默认模型）。
// 大小写不敏感，返回账号接口里的原始 id；全部过滤光时返回空（由调用方回退全量）。
func filterRecommended(models, allowed []string) []string {
	byLower := make(map[string]string, len(models))
	for _, m := range models {
		byLower[strings.ToLower(m)] = m
	}
	var out []string
	seen := map[string]bool{}
	for _, a := range allowed {
		k := strings.ToLower(strings.TrimSpace(a))
		if m, ok := byLower[k]; ok && !seen[k] {
			seen[k] = true
			out = append(out, m)
		}
	}
	return out
}

// Run 执行流程。code 为兑换码（fixconfig 不需要），phone 为手机号。
func Run(d *Deps, mode, code, phone string) (*Result, error) {
	if mode == "" {
		mode = ModeNew
	}
	code = normalizeCode(code)
	phone = state.NormalizePhone(phone)

	if mode != ModeFixConfig && code == "" {
		return nil, fmt.Errorf("兑换码不能为空")
	}
	if mode == ModeFixConfig {
		code = "" // 恢复配置不用兑换码，置空防止误用
	}
	if phone != "" && !state.ValidPhone(phone) {
		return nil, fmt.Errorf("手机号格式不对：%s（应为 1 开头的 11 位数字）", phone)
	}
	if phone == "" {
		phone = state.LoadCurrent()
	}
	if phone == "" {
		return nil, fmt.Errorf("请填写手机号")
	}
	cid := d.ClientID
	if cid == "" {
		return nil, fmt.Errorf("本版本未指定客户端，请重新下载对应版本")
	}
	if d.API == nil {
		return nil, fmt.Errorf("内部错误：API 客户端未初始化")
	}
	if d.Em == nil {
		return nil, fmt.Errorf("内部错误：事件通道未初始化")
	}
	cname := clients.Name(cid)
	d.credited = false
	d.limited = false
	d.mode = mode

	// ---- 步骤 1：连接服务器 ----
	d.Em.Step(1, "active", "正在连接服务器…")
	st, err := d.API.Status()
	if err != nil {
		return nil, fail(d, 1, "net", "连不上服务器", err.Error(), "")
	}
	d.Em.Step(1, "done", "已连接 · "+d.API.Server+"（"+st.SystemName+"）")

	// 远程配置（安装包地址 + 推荐模型）；失败不阻断
	cfg, cfgErr := d.Remote()
	if cfgErr != nil {
		cfg = nil
	}
	var installURLs map[string]string
	if cfg != nil {
		installURLs = cfg.InstallURLs
	}

	// ---- 步骤 2：登录 / 注册 ----
	d.Em.Step(2, "active", "正在登录…")
	var jwt, uid, usedPW string

	saved := state.Load(phone)
	haveSaved := saved != nil && saved.Password != ""

	// 有本机凭据先自动登录（两种模式都适用）：先试本机保存的访问令牌，失效了才调登录接口
	//（服务器对登录按 IP 限频，能不登录就不登录）
	if haveSaved {
		if saved.AccessToken != "" && saved.UID != "" {
			if _, _, e := d.API.SelfOK(saved.AccessToken, saved.UID); e == nil {
				jwt, uid, usedPW = saved.AccessToken, saved.UID, saved.Password
				d.Em.Step(2, "done", state.Mask(phone)+" · 已用本机凭据自动登录")
			}
		}
		if jwt == "" {
			ld, lerr := d.API.Login(phone, saved.Password)
			if lerr == nil {
				jwt, uid, usedPW = ld.AccessToken, itoa(ld.User.ID), saved.Password
				d.Em.Step(2, "done", state.Mask(phone)+" · 已用本机凭据自动登录")
			} else if api.IsRateLimited(lerr) {
				return nil, failLimited(d)
			}
		}
	}

	// 自动登录没成 → 三条路：
	//   redeemagain / fixconfig：弹密码框人工输入（最多 3 次）
	//   new 且本机有失效密码：也先给一次人工输入机会（账号多半已存在）
	//   new 无凭据：走注册；注册撞"已存在"再弹密码框
	if jwt == "" && (mode == ModeRedeemAgain || mode == ModeFixConfig) {
		reason := "自动登录失败，请输入账号密码登录"
		if haveSaved {
			reason = "本机保存的密码已失效（可能被客服重置过），请输入账号密码登录"
		}
		ld, pw, ok := promptLogin(d, phone, reason, 3)
		if !ok {
			if d.limited {
				return nil, failLimited(d)
			}
			return nil, fail(d, 2, "auth", "登录失败", "密码不正确或已取消", "")
		}
		jwt, uid, usedPW = ld.AccessToken, itoa(ld.User.ID), pw
		d.Em.Step(2, "done", state.Mask(phone)+" · 已登录")
	}

	if jwt == "" && mode == ModeNew {
		if haveSaved {
			// 本机有密码但登录失败：账号已存在，直接给人工输入机会
			ld, pw, ok := promptLogin(d, phone, "本机保存的密码已失效，请输入账号密码登录", 3)
			if !ok && d.limited {
				return nil, failLimited(d)
			}
			if ok {
				jwt, uid, usedPW = ld.AccessToken, itoa(ld.User.ID), pw
				d.Em.Step(2, "done", state.Mask(phone)+" · 已登录已有账号")
			}
		}
		if jwt == "" {
			pw := state.MakePassword(phone)
			d.Em.Step(2, "active", "正在注册…")
			ok, msg, rerr := d.API.Register(phone, pw)
			if api.IsRateLimited(rerr) || strings.Contains(msg, "429") {
				return nil, failLimited(d)
			}
			if rerr != nil {
				return nil, fail(d, 2, "net", "连不上服务器", rerr.Error(), "")
			}
			switch {
			case ok:
				ld, lerr := d.API.Login(phone, pw)
				if api.IsRateLimited(lerr) {
					return nil, failLimited(d)
				}
				if lerr != nil {
					return nil, fail(d, 2, "auth", "登录失败", lerr.Error(), "")
				}
				jwt, uid, usedPW = ld.AccessToken, itoa(ld.User.ID), pw
				d.Em.Step(2, "done", state.Mask(phone)+" · 新账号已注册，密码已保存本机")
			case alreadyRegistered(msg):
				// 手机号已注册过 → 人工输密码登录（最多 3 次）
				reason := "该手机号已注册过，请输入这个账号的密码登录"
				if haveSaved {
					reason = "本机保存的密码已失效，请输入账号密码登录"
				}
				ld, pw2, pok := promptLogin(d, phone, reason, 3)
				if !pok && d.limited {
					return nil, failLimited(d)
				}
				if !pok {
					return nil, fail(d, 2, "exists", "这个手机号已注册", "密码不正确或已取消", "")
				}
				jwt, uid, usedPW = ld.AccessToken, itoa(ld.User.ID), pw2
				d.Em.Step(2, "done", state.Mask(phone)+" · 已登录已有账号")
			default:
				em := msg
				if em == "" {
					em = "注册被服务器拒绝"
				}
				return nil, fail(d, 2, "register", "注册失败", em, "")
			}
		}
	}

	// 登录成功立即落盘：后面任何一步失败，下次打开都能自动登录，不用再找密码
	_ = state.Save(&state.State{Phone: phone, Password: usedPW, UID: uid, AccessToken: jwt})
	_ = state.SaveCurrent(phone)

	// ---- 兑换码消耗前的运行守卫（只在首次使用时）----
	// 客户端在跑会导致最后写配置被拒；先问清楚，避免"码已消耗、配置没写"的死局。
	// 复购不写配置，不再检查；重新配置不消耗兑换码，只在写配置前检查。
	if mode == ModeNew && IsRunningGuard(d, cid, 3) {
		return nil, fail(d, 3, "cancel", "已取消", cname+" 正在运行，本次没有兑换（兑换码未消耗）", "")
	}

	// ---- 步骤 3：兑换（fixconfig 跳过） ----
	var amountUSD, amountQuota float64
	if mode == ModeFixConfig {
		d.Em.Step(3, "skip", "仅恢复配置 · 不消耗兑换码")
	} else {
		d.Em.Step(3, "active", "正在兑换，请稍候…")
		r := redeem(d, jwt, uid, code)
		if !r.ok {
			if r.netErr != nil {
				return nil, fail(d, 3, "net", "连不上服务器", "兑换时网络出错："+r.netErr.Error(), "")
			}
			maskedCode := code
			if len(code) > 6 {
				maskedCode = code[:3] + "****" + code[len(code)-3:]
			}
			return nil, fail(d, 3, "code", "兑换码无效", fmt.Sprintf("兑换码 %s：%s", maskedCode, r.msg), "")
		}
		amountQuota = r.quota
		d.Em.Log(fmt.Sprintf("兑换成功：code=%s, 确认方式=%s", code, r.how)) // 记下用的哪个码，客服对账用
		switch {
		case r.how == "log":
			d.Em.Step(3, "done", "兑换成功（接口曾报错，已按充值记录确认）")
		case r.how == "balance":
			d.Em.Step(3, "done", fmt.Sprintf("兑换成功 · 到账 {amount:%g}（接口曾报错，已按余额复核确认）", amountQuota))
		case amountQuota > 0:
			d.Em.Step(3, "done", fmt.Sprintf("兑换成功 · 到账 {amount:%g}", amountQuota))
		default:
			d.Em.Step(3, "done", "兑换成功")
		}
		amountUSD = api.USD(amountQuota)
		d.credited = true
	}

	// 复购：只兑换，不写配置；兑换后只读体检一次客户端配置
	if mode == ModeRedeemAgain {
		return finishRedeemOnly(d, cfg, jwt, uid, phone, usedPW, amountUSD, amountQuota)
	}

	// ---- 步骤 8：下载安装客户端（仅本机未安装时；排在兑换之后，兑换码无效时不用白等下载） ----
	_, newlyInstalled, err := ensureInstalled(d, installURLs)
	if err != nil {
		return nil, err
	}

	// ---- 步骤 4：创建 / 复用令牌 ----
	d.Em.Step(4, "active", "正在生成密钥…")
	sk, reused, err := ensureToken(d, jwt, uid)
	if err != nil {
		return nil, err
	}
	if reused {
		d.Em.Step(4, "done", "已复用密钥 "+api.TokenName)
	} else {
		d.Em.Step(4, "done", "已生成密钥 "+api.TokenName)
	}
	// 密钥到手就更新到本机凭据（失败不阻断，步骤 7 还会再写一次）
	_ = state.Save(&state.State{Phone: phone, Password: usedPW, UID: uid, SK: sk})

	// ---- 步骤 5：拉取模型 ----
	d.Em.Step(5, "active", "正在获取模型列表…")
	models, err := pickModels(d, cfg, sk)
	if err != nil {
		return nil, fail(d, 5, "models", "获取模型失败", err.Error(), "")
	}
	d.Em.Step(5, "done", fmt.Sprintf("%d 个模型可用 · 默认 %s", len(models), models[0]))

	// ---- 步骤 6：写入客户端配置 ----
	// 写配置前的运行守卫（下载/安装期间用户可能把客户端打开了）
	if IsRunningGuard(d, cid, 6) {
		return nil, fail(d, 6, "cancel", "已取消", cname+" 正在运行，没有写入配置", "")
	}
	d.Em.Step(6, "active", "正在写入 "+cname+" 配置…")
	params := clients.ConfigParams{BaseURL: d.API.Server + "/v1", APIType: "openai-completions", SK: sk, Models: models}
	if cerr := d.Clients.Configure(cid, params); cerr != nil {
		// 文件可能被刚启动的应用短暂锁定，等 3 秒重试一次
		time.Sleep(3 * time.Second)
		if cerr2 := d.Clients.Configure(cid, params); cerr2 != nil {
			msg := cerr2.Error()
			low := strings.ToLower(msg)
			if strings.Contains(msg, "权限") || strings.Contains(low, "access denied") || strings.Contains(low, "access is denied") || strings.Contains(low, "regopenkeyex") {
				msg = "没有权限写入（" + msg + "），可以右键本工具选「以管理员身份运行」后重新配置"
			} else {
				msg += "（可能是客户端刚被打开占用了文件，请完全退出客户端后重新配置）"
			}
			return nil, fail(d, 6, "config", "客户端配置失败", msg, "")
		}
	}
	d.Em.Step(6, "done", cname+" 配置已写入 · 原配置已备份")

	// ---- 步骤 7：保存凭据 ----
	// 步骤 2/4 已提前落盘过，这里最后补全；失败不再中断流程（配置已写好，中断反而吓到用户）。
	d.Em.Step(7, "active", "正在保存账号信息…")
	serr := state.Save(&state.State{Phone: phone, Password: usedPW, UID: uid, SK: sk})
	if serr == nil {
		serr = state.SaveCurrent(phone)
	}
	if serr != nil {
		d.Em.Step(7, "done", "账号信息保存失败（不影响本次使用）")
	} else {
		d.Em.Step(7, "done", "已保存 · 下次打开自动登录")
	}

	// 余额 / 已使用（取不到按 0，不阻断）
	bal, used := d.API.Self(jwt, uid)
	res := &Result{
		AmountUSD:    amountUSD,
		Balance:      api.USD(bal),
		Used:         api.USD(used),
		AmountQuota:  amountQuota,
		BalanceQuota: bal,
		UsedQuota:    used,
		SK:           sk,
		Models:       models,
		ClientID:     string(cid),
		Client:       cname,
		Installed:    newlyInstalled,
		Password:     usedPW,
		Phone:        phone,
		Reused:       reused,
		Mode:         mode,
	}
	d.Em.Done(string(cid), amountUSD, cname)
	return res, nil
}

// finishRedeemOnly 复购收尾：取余额，再只读体检客户端配置（不写文件、不需要关闭客户端）。
// 体检需要的密钥优先用本机保存的；本机没有就只读查一次账号里已有的 runwu-auto 令牌（不新建）。
func finishRedeemOnly(d *Deps, cfg *remoteconfig.Config, jwt, uid, phone, pw string, amountUSD, amountQuota float64) (*Result, error) {
	cid := d.ClientID
	cname := clients.Name(cid)
	sk := ""
	if s := state.Load(phone); s != nil {
		sk = s.SK
	}
	if sk == "" {
		sk = findTokenKey(d, jwt, uid)
	}
	check := clients.CheckMissing
	var models []string
	if sk != "" {
		if ms, err := pickModels(d, cfg, sk); err == nil {
			models = ms
			check = d.Clients.Check(cid, d.API.Server+"/v1", sk, models)
		} else {
			// 模型列表取不到：只比地址和密钥，取不到不打扰用户
			check = d.Clients.Check(cid, d.API.Server+"/v1", sk, nil)
		}
	} else if d.Clients.Detect(cid).ExePath == "" {
		check = clients.CheckNotInstalled
	}
	d.Em.Log(fmt.Sprintf("复购配置体检：%s（%s）", clients.CheckLabel(check), check))

	bal, used := d.API.Self(jwt, uid)
	res := &Result{
		AmountUSD:    amountUSD,
		Balance:      api.USD(bal),
		Used:         api.USD(used),
		AmountQuota:  amountQuota,
		BalanceQuota: bal,
		UsedQuota:    used,
		SK:           sk,
		Models:       models,
		ClientID:     string(cid),
		Client:       cname,
		Password:     pw,
		Phone:        phone,
		Mode:         ModeRedeemAgain,
		Check:        check,
	}
	d.Em.Done(string(cid), amountUSD, cname)
	return res, nil
}

// pickModels 拉账号可用模型，再按远端「推荐模型」白名单过滤（全过滤光则保留全量）。
func pickModels(d *Deps, cfg *remoteconfig.Config, sk string) ([]string, error) {
	models, err := d.API.Models(sk)
	if err != nil {
		return nil, err
	}
	if len(models) == 0 {
		return nil, fmt.Errorf("账号下没有可用模型")
	}
	if cfg != nil && len(cfg.RecommendedModels) > 0 {
		if filtered := filterRecommended(models, cfg.RecommendedModels); len(filtered) > 0 {
			models = filtered
		}
	}
	return models, nil
}

// findTokenKey 只读查找账号里已有的 runwu-auto 令牌并取完整密钥；没有或出错返回空串。
func findTokenKey(d *Deps, jwt, uid string) string {
	items, err := d.API.ListTokens(jwt, uid)
	if err != nil {
		return ""
	}
	for _, it := range items {
		if it.Name == api.TokenName {
			if sk, kerr := d.API.TokenKey(jwt, uid, it.ID); kerr == nil {
				return sk
			}
			return ""
		}
	}
	return ""
}

// ensureInstalled 步骤 8：本机没装客户端就下载并静默安装。已安装时不发任何步骤事件。
// 返回检测结果与"是否本次新装"。
func ensureInstalled(d *Deps, installURLs map[string]string) (clients.DetectResult, bool, error) {
	cid := d.ClientID
	cname := clients.Name(cid)
	det := d.Clients.Detect(cid)
	if det.ExePath != "" {
		return det, false, nil
	}
	url := ""
	if installURLs != nil {
		url = installURLs[string(cid)]
	}
	if url == "" {
		return det, false, fail(d, 8, "install", "客户端安装失败", "下载地址还没配置", "")
	}
	d.Em.Step(8, "active", "正在下载 "+cname+"…")
	d.Em.ClientState("未安装 · 正在下载…", "⬇ 下载中", "dim")
	dest, dlErr := installer.FetchInstaller(url, string(cid), 15*time.Minute, func(done, total int64) {
		if total > 0 {
			pct := float64(done) / float64(total) * 100
			d.Em.DownloadProgress(pct, fmt.Sprintf("%.0f / %.0f MB", mb(done), mb(total)))
		}
	})
	if dlErr != nil {
		if strings.Contains(strings.ToLower(dlErr.Error()), "access is denied") {
			return det, false, fail(d, 8, "av", "被杀毒软件拦截", "安装包写入被拒绝（多为火绒 / 360 / Defender 拦截）："+dlErr.Error(), url)
		}
		return det, false, fail(d, 8, "install", "客户端安装失败", "下载失败："+dlErr.Error(), url)
	}
	d.Em.DownloadProgress(100, "下载完成")
	d.Em.Step(8, "active", "正在安装，请稍候…")
	d.Em.ClientState("未安装 · 正在静默安装…", "⬇ 安装中", "dim")
	if ierr := installer.SilentInstall(dest); ierr != nil {
		if strings.Contains(strings.ToLower(ierr.Error()), "access is denied") {
			return det, false, fail(d, 8, "av", "被杀毒软件拦截", "安装程序被拒绝运行："+ierr.Error(), url)
		}
		return det, false, fail(d, 8, "install", "客户端安装失败", "安装失败："+ierr.Error(), url)
	}
	// 安装器退出后注册表项 / 标记可能还没写完，轮询最多 20 秒
	for i := 0; i < 20; i++ {
		det = d.Clients.Detect(cid)
		if det.ExePath == "" && d.Clients.HasStandardExe(cid) {
			det = clients.DetectResult{Installed: true, ExePath: d.Clients.StandardExePath(cid)}
		}
		if det.ExePath != "" {
			break
		}
		time.Sleep(time.Second)
	}
	if det.ExePath == "" {
		return det, false, fail(d, 8, "install", "客户端安装失败", "安装后没有检测到 "+cname, url)
	}
	// 标记"本工具装过"，防止下次把新安装误判为残留
	_ = clients.SaveInstallMarker(cid, det.ExePath)
	d.Em.ClientState("✓ 已安装", "✓ 已安装", "ok")
	d.Em.Step(8, "done", cname+" 已安装")
	return det, true, nil
}

// promptLogin 弹密码框人工输入并尝试登录，最多 tries 次。
// 成功返回 (登录数据, 密码, true)；用户取消或全部失败返回 false。
func promptLogin(d *Deps, phone, reason string, tries int) (*api.LoginData, string, bool) {
	for i := 0; i < tries; i++ {
		pw := strings.TrimSpace(d.Em.RequestPassword(reason, state.Mask(phone)))
		if pw == "" {
			return nil, "", false // 用户取消
		}
		d.Em.Step(2, "active", "正在验证密码…")
		ld, lerr := d.API.Login(phone, pw)
		if lerr == nil {
			return ld, pw, true
		}
		if api.IsRateLimited(lerr) {
			d.limited = true // 限流不是密码错，别再让用户输了
			return nil, "", false
		}
	}
	return nil, "", false
}

// ensureToken 复用或创建 runwu-auto 令牌，返回完整 sk。
func ensureToken(d *Deps, jwt, uid string) (sk string, reused bool, err error) {
	items, lerr := d.API.ListTokens(jwt, uid)
	if lerr != nil {
		return "", false, fail(d, 4, "token", "生成密钥失败", lerr.Error(), "")
	}
	tid := 0
	for _, it := range items {
		if it.Name == api.TokenName {
			tid = it.ID
			break
		}
	}
	reused = tid > 0
	if !reused {
		if cerr := d.API.CreateToken(jwt, uid, api.TokenName); cerr != nil {
			return "", false, fail(d, 4, "token", "生成密钥失败", cerr.Error(), "")
		}
		items, lerr = d.API.ListTokens(jwt, uid)
		if lerr != nil {
			return "", false, fail(d, 4, "token", "生成密钥失败", lerr.Error(), "")
		}
		for _, it := range items {
			if it.Name == api.TokenName {
				tid = it.ID
				break
			}
		}
		if tid == 0 {
			return "", false, fail(d, 4, "token", "生成密钥失败", "列表里找不到令牌", "")
		}
	}
	sk, kerr := d.API.TokenKey(jwt, uid, tid)
	if kerr != nil {
		return "", false, fail(d, 4, "token", "生成密钥失败", kerr.Error(), "")
	}
	return sk, reused, nil
}

// redeemResult 兑换结论。
type redeemResult struct {
	ok     bool
	quota  float64 // 到账 quota；0 = 金额未知（按充值记录确认时可能拿不到金额）
	how    string  // direct 接口直接成功 / balance 按余额复核 / log 按充值记录复核
	msg    string  // 失败时的服务器信息
	netErr error   // 失败且是网络 / 限流错误
}

// redeem 兑换并确认结果。接口报错不等于没到账（代理断连、超时后重试撞"已被使用"等），
// 判失败前依次用余额差、充值记录复核；两项都确认没到账才算失败。
func redeem(d *Deps, jwt, uid, code string) redeemResult {
	balBefore, _, balErr := d.API.SelfOK(jwt, uid) // 兑换前余额快照
	if balErr != nil {
		time.Sleep(time.Second)
		balBefore, _, balErr = d.API.SelfOK(jwt, uid)
	}
	if balErr != nil {
		d.Em.Log("兑换前读取余额失败（之后改用充值记录复核）：" + balErr.Error())
	}
	haveBefore := balErr == nil
	logBefore, logErr := d.API.LatestTopupLogID(jwt, uid) // 兑换前最新充值记录（复核用）
	if logErr != nil {
		d.Em.Log("兑换前读取充值记录失败：" + logErr.Error())
	}

	tr := d.API.TopupEx(jwt, uid, code)
	if tr.Err == nil && tr.Msg == "" {
		q := tr.Quota
		if q == 0 && haveBefore {
			// 个别版本 topup 响应不带 quota：用余额差兜底
			if after, _, e := d.API.SelfOK(jwt, uid); e == nil && after > balBefore {
				q = after - balBefore
			}
		}
		return redeemResult{ok: true, quota: q, how: "direct"}
	}
	if tr.Uncertain {
		d.Em.Log(fmt.Sprintf("兑换请求曾发出但没收到响应（%v），结果待复核", tr.LostErr))
	}
	if tr.Err != nil {
		d.Em.Log(fmt.Sprintf("兑换接口报错：code=%s, error=%v", code, tr.Err))
	}
	msg, netErr := tr.Msg, tr.Err
	// 复核 1：余额差
	if q, ok := verifyTopupByBalance(d, jwt, uid, balBefore, haveBefore); ok {
		d.Em.Log(fmt.Sprintf("余额复核：已到账 %g", q))
		return redeemResult{ok: true, quota: q, how: "balance"}
	}
	// 复核 2：充值记录（余额快照没取到，或余额被同时消费抵消时兜底）
	if logErr != nil {
		d.Em.Log("充值记录复核跳过：兑换前没取到充值记录")
	} else if id, err := d.API.LatestTopupLogID(jwt, uid); err == nil && id > logBefore {
		d.Em.Log(fmt.Sprintf("充值记录复核：出现新的充值记录（ID %d > %d），按已到账处理", id, logBefore))
		q := 0.0
		if haveBefore {
			if after, _, e := d.API.SelfOK(jwt, uid); e == nil && after > balBefore {
				q = after - balBefore
			}
		}
		return redeemResult{ok: true, quota: q, how: "log"}
	} else if err != nil {
		d.Em.Log("读取充值记录失败：" + err.Error())
	}
	d.Em.Log(fmt.Sprintf("兑换失败：code=%s, msg=%s, err=%v", code, msg, netErr))
	if netErr != nil {
		return redeemResult{netErr: netErr}
	}
	return redeemResult{msg: msg}
}

// topupVerifyWait 余额复核前的等待（给服务端落账留时间；测试可调 0）。
var topupVerifyWait = 2 * time.Second

// verifyTopupByBalance 兑换接口报错后的余额复核：余额比兑换前快照增加了就认定已扣码到账，
// 返回（到账额度=差值, true）。复核仅在「兑换前快照确实取到」时进行——快照取失败按 0 兜底会
// 把无关的余额增长误判成兑换到账。并发给他人充值等极端场景误判为成功，影响远小于
// 把已到账误报成失败（问题清单 #3），可接受。
func verifyTopupByBalance(d *Deps, jwt, uid string, balBefore float64, haveBefore bool) (float64, bool) {
	if !haveBefore {
		return 0, false
	}
	time.Sleep(topupVerifyWait)
	balAfter, _, err := d.API.SelfOK(jwt, uid)
	if err != nil || balAfter <= balBefore {
		return 0, false
	}
	return balAfter - balBefore, true
}

// IsRunningGuard 客户端进程守卫：
//   - 无进程 / 只有已终止的僵尸残留（线程数=0，杀不掉也无影响）→ 直接放行，僵尸记一条日志；
//   - 有可见窗口（真在运行）→ 弹确认框（取消 / 我自己关闭 / 帮我关闭并继续），
//     等到窗口关掉再继续；用户取消返回 true；
//   - 只剩后台残留（无窗口的活进程，如托盘）→ 自动结束并记日志，不打扰用户。
func IsRunningGuard(d *Deps, cid clients.ID, step int) bool {
	names := clients.ProcessNames(cid)
	if len(names) == 0 || !clients.IsRunning(names...) {
		return false
	}
	cname := clients.Name(cid)
	if !clients.LiveRunning(names...) {
		if clients.ZombieRunning(names...) {
			d.Em.Log("检测到 " + cname + " 的已终止残留进程（无窗口、无影响），忽略继续")
		}
		return false
	}
	if clients.VisibleRunning(names...) {
		if !d.Em.ConfirmRunning(cname) {
			return true
		}
		if !clients.LiveRunning(names...) {
			return false
		}
	}
	// 无窗口的活进程：强杀是安全的（写完配置本来也要求重启客户端生效）
	if err := clients.KillProcesses(names...); err == nil && !clients.LiveRunning(names...) {
		d.Em.Log("检测到后台残留的 " + cname + " 进程（无窗口），已自动结束")
		return false
	}
	// 清理失败（如被杀软保护）：后台进程一般不锁配置文件，继续写；写失败由重试和出错面板兜底
	d.Em.Log("后台残留的 " + cname + " 进程无法结束，继续执行")
	return false
}

// failLimited 服务器限流（HTTP 429）：不是密码错也不是断网，等几分钟再试即可。
func failLimited(d *Deps) error {
	return fail(d, 2, "limited", "操作太频繁", api.ErrRateLimited.Error(), "")
}

func fail(d *Deps, step int, kind, title, message, copyText string) error {
	d.Em.Error(ErrInfo{
		Step: step, Kind: kind, Title: title, Message: message, Copy: copyText,
		Credited: d.credited, Mode: d.mode,
	})
	d.Em.Log(fmt.Sprintf("失败 [%s] 步骤%d %s：%s", kind, step, title, message))
	return fmt.Errorf("%s：%s", title, message)
}

func mb(b int64) float64 { return float64(b) / 1024 / 1024 }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
