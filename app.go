package main

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"runwu-newbie-gui/internal/api"
	"runwu-newbie-gui/internal/clients"
	"runwu-newbie-gui/internal/flow"
	"runwu-newbie-gui/internal/localcfg"
	"runwu-newbie-gui/internal/remoteconfig"
	"runwu-newbie-gui/internal/state"
	"runwu-newbie-gui/internal/version"
)

// App Wails 绑定层（v0.3：一颗 exe，版本与服务器由同目录配置文件决定）。
type App struct {
	ctx context.Context
	lc  localcfg.Result // 本包配置文件读取结果（main 里读好传入）

	mu  sync.Mutex // 保护 api / st / rcfg / connectFailed / serverSrc / lastErr / lastCheck
	api *api.Client
	mgr *clients.Manager
	// 连通探测产物（app.connect 成功后填充；与 api 同受 mu 保护）
	st        *api.StatusData      // 探测成功那次的 /api/status（GetAppInfo 展示规则复用）
	rcfg      *remoteconfig.Config // 远程配置（与 st 同源）
	serverSrc string               // 当前服务器的来源（诊断信息用）
	// 连通状态：connectDone 在首次探测结束（成功失败都算）时关闭
	connectDone   chan struct{}
	connectFailed bool // 最近一次探测全部候选失败 → StartFlow 里再重试一次

	confirm chan string // 「客户端正在运行」弹窗的答复：cancel / wait / kill
	pw      chan string // 密码输入框的用户答复

	busyMu    sync.Mutex
	busy      bool
	clientID  clients.ID
	lastRes   *flow.Result
	lastErr   *flow.ErrInfo // 最近一次流程错误（诊断信息用）
	lastCheck string        // 最近一次配置体检结论（诊断信息用）
}

// NewApp 创建应用。lc.OK=false 时只显示「请先解压」页，StartFlow 一律拒绝。
func NewApp(lc localcfg.Result) *App {
	cid := clients.ID("")
	if lc.OK && version.IsSupported(lc.Client) {
		cid = clients.ID(lc.Client)
	}
	return &App{
		lc:          lc,
		confirm:     make(chan string, 1),
		pw:          make(chan string, 1),
		clientID:    cid,
		connectDone: make(chan struct{}),
	}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	mgr, err := clients.NewManager()
	if err != nil {
		runtime.LogError(ctx, "init clients manager: "+err.Error())
	}
	a.mgr = mgr
	if !a.lc.OK {
		a.writeLog(fmt.Sprintf("读取配置文件失败：%s（%s）exe 目录=%s 压缩包内=%v", a.lc.Reason, a.lc.Detail, a.lc.ExeDir, a.lc.InArchive))
	}
	// 占位客户端：连真正服务器在后台 connect 里做（探测 + 远程「服务地址」覆盖）。
	// 读不到配置文件时也照常连接：只为联系客服弹窗取二维码，不会执行任何流程。
	a.api = api.New(api.DefaultServer)
	go a.connect(3 * time.Second)
}

// isBusy / setBusy 流程执行标记（前端调用与流程 goroutine 并发访问）。
func (a *App) isBusy() bool {
	a.busyMu.Lock()
	defer a.busyMu.Unlock()
	return a.busy
}

// tryBusy 原子地占用执行标记；已被占用返回 false。
func (a *App) tryBusy() bool {
	a.busyMu.Lock()
	defer a.busyMu.Unlock()
	if a.busy {
		return false
	}
	a.busy = true
	return true
}

func (a *App) setBusy(v bool) {
	a.busyMu.Lock()
	a.busy = v
	a.busyMu.Unlock()
}

// ---- 服务器连通：候选探测 + 远程「服务地址」覆盖 ----
//
// 引导顺序（设计文档 v0.3 §4.3）：配置文件 server（有值时只用它）→ 本机上次成功记录 → 内置地址。
// 连上后读它的远程配置；若「服务地址」条目指向另一台且可达，则整体切换过去并记忆。
// 以后换服务器只需改后台配置，不用重新发版。两台服务器互不兜底：
// 老用户固定旧服务器（旧版 exe 内置旧 IP），新用户固定最新域名。
//
// 并发约定：connect 至多跑两次——startup 后台一次、StartFlow 里失败重试一次；
// 重试只发生在 connectDone 关闭（后台那次已结束）之后，因此不会并发执行。

// connect 按候选顺序探测，连上第一台可用的服务器并应用远程覆盖。
// 全部失败时保留占位客户端（后续请求自然拿到网络错误），置 connectFailed 供重试。
func (a *App) connect(timeout time.Duration) {
	defer a.closeConnectDone()

	saved := ""
	if a.lc.Server == "" {
		saved = state.LoadServer() // 配置文件有 server 时不读本机记忆
	}
	cands := localcfg.ServerCandidates(a.lc.Server, saved, api.BootstrapServers())

	var picked *api.Client
	var st *api.StatusData
	src := ""
	for _, s := range cands {
		c, s2, err := api.Probe(s, timeout)
		if err != nil {
			a.logf("connect %s: %v", s, err)
			continue
		}
		picked, st = c, s2
		switch {
		case a.lc.Server != "":
			src = "配置文件"
		case s == localcfg.NormalizeServer(saved):
			src = "本机记录"
		default:
			src = "内置地址"
		}
		break
	}

	if picked == nil {
		a.mu.Lock()
		a.connectFailed = true
		if a.serverSrc == "" && len(cands) > 0 {
			// 连不上也让后续请求打到首选候选上（配置文件 server 优先），而不是占位的内置地址
			a.api = api.New(cands[0])
			a.serverSrc = "配置文件"
			if a.lc.Server == "" {
				a.serverSrc = "未连通"
			}
		}
		a.mu.Unlock()
		a.logf("connect: 所有候选服务器都不可达（%d 个候选）", len(cands))
		return
	}

	// 远程覆盖：后台「API地址」页的「服务地址」条目（不持锁做网络探测）
	cfg0 := remoteconfig.FromStatus(st)
	if cfg0.Server != "" && cfg0.Server != picked.Server {
		if c2, st2, err := api.Probe(cfg0.Server, timeout); err == nil {
			a.logf("connect: 按远程配置切换服务器 %s → %s", picked.Server, c2.Server)
			picked, st = c2, st2
			src = "后台服务地址"
		} else {
			a.logf("connect: 远程服务地址 %s 不可达（%v），继续用 %s", cfg0.Server, err, picked.Server)
		}
	}
	cfg := remoteconfig.FromStatus(st)
	_ = state.SaveServer(picked.Server) // 记忆，下次启动先试它（配置文件有 server 时不读）

	a.mu.Lock()
	a.api, a.st, a.rcfg = picked, st, cfg
	a.serverSrc = src
	a.connectFailed = false
	a.mu.Unlock()
	a.logf("connect: 已连接 %s", picked.Server)
}

// closeConnectDone 首次探测结束时关闭 connectDone（幂等）。
func (a *App) closeConnectDone() {
	a.mu.Lock()
	defer a.mu.Unlock()
	select {
	case <-a.connectDone:
	default:
		close(a.connectDone)
	}
}

// waitConnect 等首次连通探测结束（最多 max）。探测已在后台跑；这里只等结果，
// 不主动发起第二次（StartFlow 的失败重试路径除外）。
func (a *App) waitConnect(max time.Duration) {
	select {
	case <-a.connectDone:
	case <-time.After(max):
	}
}

// currentAPI 返回当前 API 客户端（可能已被远程「服务地址」覆盖）。
func (a *App) currentAPI() *api.Client {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.api
}

// logf 记 Wails 日志（ctx 未就绪时忽略）。
// 同时写进 redemption.log：连接失败的原因要能在「复制诊断信息」里看到。
func (a *App) logf(format string, args ...any) {
	a.writeLog(fmt.Sprintf(format, args...))
	if a.ctx != nil {
		runtime.LogErrorf(a.ctx, format, args...)
	}
}

// isNetErr 是否为网络层错误（连不上 / 超时 / 代理出错），区别于服务器明确拒绝。
func isNetErr(err error) bool {
	s := err.Error()
	return strings.Contains(s, "网络请求失败") || strings.Contains(s, "HTTP 5") || strings.Contains(s, "timeout") ||
		strings.Contains(s, "响应解析失败")
}

// ---- 事件发射器（flow.Emitter 实现）----

func (a *App) Step(step int, st string, detail string) {
	runtime.EventsEmit(a.ctx, "flow:step", map[string]any{"step": step, "st": st, "detail": detail})
	if st == "done" || st == "skip" {
		a.writeLog(fmt.Sprintf("步骤%d %s：%s", step, st, detail))
	}
}

func (a *App) ClientState(txt, chip, chipKind string) {
	runtime.EventsEmit(a.ctx, "flow:clientstate", map[string]any{"txt": txt, "chip": chip, "kind": chipKind})
}

func (a *App) DownloadProgress(pct float64, label string) {
	runtime.EventsEmit(a.ctx, "flow:dl", map[string]any{"pct": pct, "label": label})
}

// Error 结构化错误：kind 供前端选择对应面板与按钮；credited 告诉用户额度有没有受影响。
func (a *App) Error(e flow.ErrInfo) {
	a.mu.Lock()
	ec := e
	a.lastErr = &ec
	a.mu.Unlock()
	runtime.EventsEmit(a.ctx, "flow:error", e)
}

func (a *App) Log(line string) {
	a.writeLog(line)
}

func (a *App) Done(kind string, amountUSD float64, clientName string) {
	runtime.EventsEmit(a.ctx, "flow:done", map[string]any{
		"amount": amountUSD, "client": clientName,
	})
}

// ConfirmRunning 弹「客户端正在运行」确认框，阻塞到客户端窗口关闭（true）或用户取消（false）。
// 答复（ConfirmFlow）：cancel 取消；wait 我自己关闭（弹窗变为等待态）；kill 帮我关闭并继续。
// 期间每秒查一次窗口：用户无论点没点「我自己关闭」，只要关掉了客户端就自动继续。上限 10 分钟。
func (a *App) ConfirmRunning(name string) bool {
	select {
	case <-a.confirm:
	default:
	}
	runtime.EventsEmit(a.ctx, "flow:confirm", map[string]any{"name": name})
	names := clients.ProcessNames(a.clientID)
	done := func(ok bool) bool {
		runtime.EventsEmit(a.ctx, "flow:confirmclose", map[string]any{"ok": ok})
		return ok
	}
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	deadline := time.After(10 * time.Minute)
	for {
		select {
		case act := <-a.confirm:
			switch act {
			case "cancel":
				return done(false)
			case "kill":
				err := clients.KillProcesses(names...)
				time.Sleep(800 * time.Millisecond)
				if !clients.VisibleRunning(names...) {
					a.writeLog("用户选择「帮我关闭并继续」，已结束 " + name)
					return done(true)
				}
				msg := "没能自动关闭 " + name + "，请手动关闭它"
				if err != nil {
					a.writeLog("结束 " + name + " 失败：" + err.Error())
				}
				runtime.EventsEmit(a.ctx, "flow:confirmwait", map[string]any{"msg": msg})
			}
		case <-tick.C:
			if !clients.VisibleRunning(names...) {
				return done(true)
			}
		case <-deadline:
			return done(false)
		}
	}
}

// RequestPassword 弹密码输入框，阻塞等用户输入或取消（上限 10 分钟，超时按取消）。
func (a *App) RequestPassword(reason, maskedPhone string) string {
	select {
	case <-a.pw:
	default:
	}
	runtime.EventsEmit(a.ctx, "flow:needpw", map[string]any{"reason": reason, "phone": maskedPhone})
	select {
	case pw := <-a.pw:
		return pw
	case <-time.After(10 * time.Minute):
		return ""
	}
}

// ---- 前端绑定 ----

// AppInfo 启动信息。
type AppInfo struct {
	ClientID    string       `json:"clientId"`
	ClientName  string       `json:"clientName"`
	ClientShort string       `json:"clientShort"`
	Title       string       `json:"title"`
	Server      string       `json:"server"`
	APIBase     string       `json:"apiBase"`
	Version     string       `json:"version"`
	Display     *api.Display `json:"display"` // 额度展示规则（与 new-api 控制台一致）；取不到为 null，前端按 USD 兜底
}

// SaveResult 完成页数据。金额同时给 USD 与原始 quota：前端按服务端展示规则格式化，见 api.Display。
type SaveResult struct {
	AmountUSD    float64  `json:"amountUsd"`
	Balance      float64  `json:"balance"`
	Used         float64  `json:"used"`
	AmountQuota  float64  `json:"amountQuota"`
	BalanceQuota float64  `json:"balanceQuota"`
	UsedQuota    float64  `json:"usedQuota"`
	SK           string   `json:"sk"`
	Models       []string `json:"models"`
	Client       string   `json:"client"`
	ClientShort  string   `json:"clientShort"`
	Installed    bool     `json:"installed"`
	Username     string   `json:"username"`
	Mode         string   `json:"mode"`  // 本次流程模式（fixconfig 时完成页不显示金额）
	Check        string   `json:"check"` // 复购后的配置体检结论（ok / mismatch / missing / notinstalled / unknown）
}

// SavedAccount 本机已保存账号（欢迎回来页 / 表单页状态条用）。
// 不回传密码（前端不需要，规则即手机号后 8 位）；sk 与 GetResult 一致回传，仅供页面复制展示。
type SavedAccount struct {
	Authed       bool     `json:"authed"` // 本机存有可用账号（含离线场景）
	Online       bool     `json:"online"` // 刚才实时登录并取到余额（false 时余额显示占位）
	Username     string   `json:"username"`
	Balance      float64  `json:"balance"`
	Used         float64  `json:"used"`
	BalanceQuota float64  `json:"balanceQuota"`
	UsedQuota    float64  `json:"usedQuota"`
	SK           string   `json:"sk"`
	Models       []string `json:"models"`
	Updated      string   `json:"updated"` // 上次配置时间（yyyy-MM-dd HH:mm:ss）
	// Offline 取不到余额的原因：net 连不上服务器 / limited 登录太频繁被限流 / auth 本机密码失效
	Offline string `json:"offline"`
}

// GetAppInfo 版本信息 + 展示规则（展示规则取不到时前端按 USD 兜底，不阻断启动）。
// 优先用启动探测缓存的 status；缓存没有（探测失败/未完成）再现场取一次。
func (a *App) GetAppInfo() *AppInfo {
	a.waitConnect(6 * time.Second)
	cid := a.clientID
	a.mu.Lock()
	c := a.api
	st := a.st
	a.mu.Unlock()

	var disp *api.Display
	if st != nil {
		d := api.DisplayFromStatus(st)
		disp = &d
	} else {
		cc := api.NewTimeout(c.Server, 4*time.Second)
		if s2, err := cc.Status(); err == nil {
			d := api.DisplayFromStatus(s2)
			disp = &d
		}
	}
	return &AppInfo{
		ClientID:    string(cid),
		ClientName:  clients.Name(cid),
		ClientShort: clients.Short(cid),
		Title:       "润物AI 配置工具 · " + clients.Short(cid) + " 版",
		Server:      c.Server,
		APIBase:     c.Server + "/v1",
		Version:     version.AppVersion,
		Display:     disp,
	}
}

// ClientStatus 表单页「将要配置的客户端」卡片的真实状态。
type ClientStatus struct {
	Installed bool   `json:"installed"` // 检测到已安装（找到可执行文件）
	ExePath   string `json:"exePath"`
	Running   bool   `json:"running"` // 客户端正在运行
}

// GetClientStatus 表单页客户端卡片按真实检测结果渲染，不再写死「未安装」。
// 注意：Wails 的 OnStartup 与前端加载并发，前端可能在 startup 之前就调到这里（a.mgr 仍为 nil）。
// 此时不能返回"未安装"（会误报），而是等 mgr 就绪（最多 3 秒）再检测。
// ensureMgr 确保 clients manager 可用；startup 失败或异常时懒重建。成功返回 true。
func (a *App) ensureMgr() bool {
	if a.mgr != nil {
		return true
	}
	mgr, err := clients.NewManager()
	if err != nil {
		if a.ctx != nil {
			runtime.LogError(a.ctx, "ensureMgr: "+err.Error())
		}
		return false
	}
	a.mgr = mgr
	return true
}

func (a *App) GetClientStatus() ClientStatus {
	out := ClientStatus{}
	mgr := a.mgr
	for i := 0; i < 30 && mgr == nil; i++ { // 最多等 3 秒
		time.Sleep(100 * time.Millisecond)
		mgr = a.mgr
	}
	if !a.ensureMgr() {
		return out
	}
	det := a.mgr.Detect(a.clientID)
	if det.ExePath != "" {
		out.Installed = true
		out.ExePath = det.ExePath
	}
	out.Running = clients.LiveRunning(clients.ProcessNames(a.clientID)...)
	// 检测留痕（售后排查用）：追加一行到 %APPDATA%\润物AI\logs\detect.log
	//（v0.3 起不再写到 exe 旁边，避免在用户下载目录里留文件）。写失败静默忽略。
	line := fmt.Sprintf("%s GetClientStatus[%s] installed=%v exe=%q running=%v home=%q\n",
		time.Now().Format("2006-01-02 15:04:05"), a.clientID, out.Installed, out.ExePath, out.Running, a.mgr.Home)
	appendFile(filepath.Join(a.LogDir(), "detect.log"), line)
	return out
}

// IsClientRunning 轻量探针：客户端进程是否在运行（前端轮询用，不做全量检测）。
func (a *App) IsClientRunning() bool {
	if !a.ensureMgr() {
		return false
	}
	return clients.LiveRunning(clients.ProcessNames(a.clientID)...)
}

// GetSavedAccount 本机已存账号：欢迎回来页展示账号 / 额度 / 密钥 / 模型。
// 本机存有账号即返回 authed=true（离线时 online=false，余额与模型显示占位）；
// 无凭据返回 authed=false（前端走新用户表单）。
// 用短超时客户端：断网时启动页不至于卡在默认 30 秒超时上。
func (a *App) GetSavedAccount() *SavedAccount {
	out := &SavedAccount{}
	phone := state.NormalizePhone(state.LoadCurrent())
	if phone == "" {
		return out
	}
	saved := state.Load(phone)
	if saved == nil || saved.Password == "" {
		return out
	}
	out.Authed = true
	out.Username = phone
	out.SK = saved.SK
	out.Updated = saved.Updated
	// 启动页最长约 6 秒：等连通最多 4 秒，连不上直接按离线显示，不再白等登录超时
	a.waitConnect(4 * time.Second)
	a.mu.Lock()
	offline := a.connectFailed
	a.mu.Unlock()
	if offline {
		out.Offline = "net"
		a.writeLog("欢迎页：服务器连不上，按离线显示")
		return out
	}
	c := api.NewTimeout(a.currentAPI().Server, 4*time.Second)
	// 先用本机保存的访问令牌取余额，失效了才登录（服务器对登录按 IP 限频，每次打开都登录很容易被限）
	var bal, used float64
	ok := false
	if saved.AccessToken != "" && saved.UID != "" {
		if b, u, e := c.SelfOK(saved.AccessToken, saved.UID); e == nil {
			bal, used, ok = b, u, true
		}
	}
	if !ok {
		ld, err := c.Login(phone, saved.Password)
		if err != nil {
			switch {
			case api.IsRateLimited(err):
				out.Offline = "limited"
			case isNetErr(err):
				out.Offline = "net"
			default:
				out.Offline = "auth"
			}
			a.writeLog(fmt.Sprintf("欢迎页：登录失败（%s）：%v", out.Offline, err))
			return out
		}
		uid := fmt.Sprintf("%d", ld.User.ID)
		_ = state.Save(&state.State{Phone: phone, Password: saved.Password, UID: uid, AccessToken: ld.AccessToken})
		b, u, e := c.SelfOK(ld.AccessToken, uid)
		if e != nil {
			out.Offline = "net"
			a.writeLog("欢迎页：读取余额失败：" + e.Error())
			return out
		}
		bal, used = b, u
	}
	out.Online = true
	out.Balance, out.Used = api.USD(bal), api.USD(used)
	out.BalanceQuota, out.UsedQuota = bal, used // 原始 quota，前端按展示规则换算
	if saved.SK != "" {
		if ms, merr := c.Models(saved.SK); merr == nil {
			a.mu.Lock()
			var rec []string
			if a.rcfg != nil {
				rec = a.rcfg.RecommendedModels
			}
			a.mu.Unlock()
			out.Models = flow.ApplyRecommended(ms, rec) // 与写入客户端的顺序一致，第一个为默认
		}
	}
	return out
}

// Edition 本包版本判定结果（前端启动第一件事：OK=false 显示「请先解压」页）。
type Edition struct {
	OK          bool   `json:"ok"`
	ClientID    string `json:"clientId"`
	ClientName  string `json:"clientName"`
	ClientShort string `json:"clientShort"`
	Reason      string `json:"reason"`    // missing / invalid / badclient
	InArchive   bool   `json:"inArchive"` // 看起来是在压缩包里直接打开的
	FileName    string `json:"fileName"`  // 配置文件名
	Version     string `json:"version"`
}

// GetEdition 立即返回（不等网络）。
func (a *App) GetEdition() Edition {
	e := Edition{
		OK: a.lc.OK, Reason: a.lc.Reason, InArchive: a.lc.InArchive,
		FileName: localcfg.FileName, Version: version.AppVersion,
	}
	if a.lc.OK {
		e.ClientID = string(a.clientID)
		e.ClientName = clients.Name(a.clientID)
		e.ClientShort = clients.Short(a.clientID)
	}
	return e
}

// StartFlow 启动流程（异步，前端订阅 flow:* 事件）。
// mode: "new" / "redeemagain" / "fixconfig"（只修复配置，不需要兑换码）。返回空串表示已启动。
func (a *App) StartFlow(mode, code, phone string) string {
	if !a.lc.OK {
		return "工具缺少配置文件，请先完整解压压缩包后再打开"
	}
	switch mode {
	case flow.ModeNew, flow.ModeRedeemAgain, flow.ModeFixConfig:
	default:
		return "未知模式：" + mode
	}
	phone = state.NormalizePhone(phone)
	if phone != "" && !state.ValidPhone(phone) {
		return "请输入正确的 11 位手机号"
	}
	if mode == flow.ModeNew && phone == "" {
		return "请填写手机号"
	}
	if mode != flow.ModeNew && state.LoadCurrent() == "" && phone == "" {
		return "本机没有保存账号，请填写手机号"
	}
	if !a.tryBusy() {
		return "已有任务在执行中，请等待完成"
	}
	a.mu.Lock()
	a.lastRes = nil // 清掉上一次的结果，避免旧数据串页
	a.lastErr = nil
	a.mu.Unlock()
	if !a.ensureMgr() {
		a.setBusy(false)
		return "内部初始化失败（无法解析用户主目录），请重启本工具；若反复出现请联系客服"
	}
	go func() {
		defer a.setBusy(false)
		// 等启动探测结束；上次探测全失败（如打开工具时还没联网）就这里再试一次，
		// 保证 flow 起跑时用的是"探测+远程覆盖"之后的服务器。放在 goroutine 里，前端不会卡住。
		a.waitConnect(8 * time.Second)
		a.mu.Lock()
		needRetry := a.connectFailed
		a.mu.Unlock()
		if needRetry {
			a.connect(3 * time.Second)
		}
		c := a.currentAPI()
		deps := &flow.Deps{
			API:     c,
			Clients: a.mgr,
			Remote: func() (*remoteconfig.Config, error) {
				return remoteconfig.Fetch(c)
			},
			Em:       a,
			ClientID: a.clientID,
		}
		a.writeLog(fmt.Sprintf("开始 mode=%s client=%s server=%s", mode, a.clientID, c.Server))
		res, err := flow.Run(deps, mode, code, phone)
		if err != nil {
			a.writeLog("结束（失败）：" + err.Error())
		}
		a.mu.Lock()
		if err == nil && res != nil {
			a.lastRes = res
			if res.Check != "" {
				a.lastCheck = res.Check
			}
		}
		a.mu.Unlock()
	}()
	return ""
}

// PasswordAnswer 前端密码框的答复（空串 = 取消）。
func (a *App) PasswordAnswer(pw string) {
	select {
	case a.pw <- pw:
	default:
	}
}

// ConfirmFlow 用户对「客户端正在运行」弹窗的答复：cancel / wait / kill。
func (a *App) ConfirmFlow(action string) {
	switch action {
	case "cancel", "wait", "kill":
	default:
		return
	}
	select {
	case a.confirm <- action:
	default:
	}
}

// GetResult 取本次流程结果（完成页）。
func (a *App) GetResult() *SaveResult {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.lastRes == nil {
		return nil
	}
	cid := clients.ID(a.lastRes.ClientID)
	return &SaveResult{
		AmountUSD:    a.lastRes.AmountUSD,
		Balance:      a.lastRes.Balance,
		Used:         a.lastRes.Used,
		AmountQuota:  a.lastRes.AmountQuota,
		BalanceQuota: a.lastRes.BalanceQuota,
		UsedQuota:    a.lastRes.UsedQuota,
		SK:           a.lastRes.SK,
		Models:       a.lastRes.Models,
		Client:       a.lastRes.Client,
		ClientShort:  clients.Short(cid),
		Installed:    a.lastRes.Installed,
		Username:     a.lastRes.Phone,
		Mode:         a.lastRes.Mode,
		Check:        a.lastRes.Check,
	}
}

// OpenSystem 标题栏「访问润物AI系统」：用系统浏览器打开控制台首页（没登录时 new-api 会先跳登录页）。
func (a *App) OpenSystem() {
	openBrowser(a.currentAPI().Server + "/console")
}

// OpenUsage 欢迎页「查看用量」：打开控制台的使用日志页（new-api 前端路由 /console/log）。
func (a *App) OpenUsage() {
	openBrowser(a.currentAPI().Server + "/console/log")
}

// LaunchClient 打开客户端。
func (a *App) LaunchClient() string {
	if a.mgr == nil {
		return "客户端管理器未初始化"
	}
	det := a.mgr.Detect(a.clientID)
	if det.ExePath == "" {
		return "未检测到 " + clients.Name(a.clientID) + "，请先完成配置或手动安装"
	}
	if err := a.mgr.Launch(a.clientID, det); err != nil {
		return err.Error()
	}
	return ""
}

// WaitClientWindow 等待客户端可见窗口出现（首次启动要加载组件，约 10 秒上下）。
// 最多等 timeoutSec 秒，窗口出现立即返回 true；超时返回 false。
// 前端据此把「启动中…」换成确认提示，消除点击后 10 秒黑盒等待。
func (a *App) WaitClientWindow(timeoutSec int) bool {
	names := clients.ProcessNames(a.clientID)
	if len(names) == 0 {
		return false
	}
	if clients.VisibleRunning(names...) {
		return true // 已在运行（窗口可见）：立即确认
	}
	deadline := time.Now().Add(time.Duration(timeoutSec) * time.Second)
	for time.Now().Before(deadline) {
		time.Sleep(500 * time.Millisecond)
		if clients.VisibleRunning(names...) {
			return true
		}
	}
	return false
}

// RestoreOriginal 还原客户端配置到本工具修改前（.runwu-bak）。
// 返回空串成功，否则错误提示。
func (a *App) RestoreOriginal() string {
	if a.mgr == nil {
		return "客户端管理器未初始化"
	}
	ok, err := a.mgr.Restore(a.clientID)
	if err != nil {
		return "还原失败：" + err.Error()
	}
	if !ok {
		return "没有找到备份文件（可能尚未修改过配置）"
	}
	return ""
}

// SaveAccountToDesktop 把账号信息存成桌面 txt（便于联系客服时报手机号）。
// 文件里不含密码明文与密钥（密码规则=手机号后 8 位，无需抄写）。
// 返回空串成功，否则错误提示。
func (a *App) SaveAccountToDesktop() string {
	phone := state.NormalizePhone(state.LoadCurrent())
	if phone == "" {
		return "本机没有保存账号"
	}
	desktop := desktopDir()
	if desktop == "" {
		return "找不到桌面目录"
	}
	var b strings.Builder
	b.WriteString("润物AI 账号信息\n")
	b.WriteString("==================\n\n")
	b.WriteString("手机号：" + phone + "\n")
	b.WriteString("密码：手机号后 8 位（本机已保存，无需抄写）\n")
	b.WriteString("余额/用量：打开润物AI 系统首页即可查看\n")
	b.WriteString("保存时间：" + time.Now().Format("2006-01-02 15:04") + "\n")
	p := filepath.Join(desktop, "润物AI账号-"+state.Mask(phone)+".txt")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		return "写入失败：" + err.Error()
	}
	// 打开资源管理器并选中该文件
	_ = exec.Command("explorer", "/select,"+p).Start()
	return ""
}

// desktopDir 找用户桌面目录（OneDrive 重定向优先）。
func desktopDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	cands := []string{
		filepath.Join(home, "Desktop"),
		filepath.Join(home, "OneDrive", "Desktop"),
	}
	if od := os.Getenv("ONEDRIVE"); od != "" {
		cands = append([]string{filepath.Join(od, "Desktop")}, cands...)
	}
	for _, d := range cands {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			return d
		}
	}
	// 都没命中：兜底用 USERPROFILE\Desktop 并确保存在
	d := filepath.Join(home, "Desktop")
	if err := os.MkdirAll(d, 0o755); err == nil {
		return d
	}
	return ""
}

// OpenLogsDir 打开日志目录（不存在则创建）。
func (a *App) OpenLogsDir() {
	dir := a.LogDir()
	_ = os.MkdirAll(dir, 0o755)
	_ = exec.Command("explorer", dir).Start()
}

// LogDir 日志目录。
func (a *App) LogDir() string {
	appdata := os.Getenv("APPDATA")
	return filepath.Join(appdata, "润物AI", "logs")
}

// writeLog 写日志到 logs/redemption.log（追加，失败静默忽略）。
func (a *App) writeLog(line string) {
	dir := a.LogDir()
	_ = os.MkdirAll(dir, 0o755)
	timestamp := time.Now().Format("2006-01-02 15:04:05")
	appendFile(filepath.Join(dir, "redemption.log"), fmt.Sprintf("[%s] %s\n", timestamp, line))
}

// appendFile 追加写文件（目录不存在则创建），失败静默忽略。
func appendFile(path, text string) {
	_ = os.MkdirAll(filepath.Dir(path), 0o755)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	_, _ = f.WriteString(text)
	_ = f.Close()
}

// beforeClose 任务进行中时拦一道，防止用户误关窗口导致配置中断。
// 返回 true = 阻止关闭。
func (a *App) beforeClose(ctx context.Context) bool {
	if !a.isBusy() {
		return false
	}
	ans, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
		Type:          runtime.QuestionDialog,
		Title:         "任务进行中",
		Message:       "配置任务正在进行中，现在退出可能中断配置。确定要退出吗？",
		Buttons:       []string{"继续退出", "继续任务"},
		DefaultButton: "继续任务",
		CancelButton:  "继续任务",
	})
	if err != nil {
		return false // 弹框失败就不拦，别把用户锁在窗口里
	}
	return ans != "继续退出"
}

func openBrowser(url string) {
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func maskKey(k string) string {
	if len(k) <= 10 {
		return k
	}
	return k[:6] + "…" + k[len(k)-4:]
}
