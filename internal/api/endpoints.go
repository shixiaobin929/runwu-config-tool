package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// ErrRateLimited 服务器限流（HTTP 429）。new-api 对登录 / 注册按 IP 限频，
// 短时间内反复打开工具或反复测试就会撞上，要等几分钟才解除（实测 Retry-After 约 9 分钟）。
var ErrRateLimited = errors.New("操作太频繁，服务器暂时限制了登录（HTTP 429）")

// IsRateLimited 错误是否为服务器限流。
func IsRateLimited(err error) bool {
	return err != nil && (errors.Is(err, ErrRateLimited) || strings.Contains(err.Error(), "HTTP 429"))
}

// ---- 数据结构 ----

// StatusData GET /api/status 的 data（只取用到的字段）。
type StatusData struct {
	SystemName                     string  `json:"system_name"`
	RegisterEnabled                bool    `json:"register_enabled"`
	PasswordRegisterEnabled        bool    `json:"password_register_enabled"`
	EmailVerification              bool    `json:"email_verification"`
	TurnstileCheck                 bool    `json:"turnstile_check"`
	PasswordLoginEnabled           bool    `json:"password_login_enabled"`
	PasswordLoginEncryptionEnabled bool    `json:"password_login_encryption_enabled"`
	QuotaPerUnit                   float64 `json:"quota_per_unit"`
	QuotaDisplayType               string  `json:"quota_display_type"` // USD | CNY | TOKENS | CUSTOM
	DisplayInCurrency              bool    `json:"display_in_currency"`
	CustomCurrencySymbol           string  `json:"custom_currency_symbol"`        // CUSTOM 时的符号，如 "TOKEN-"
	CustomCurrencyExchangeRate     float64 `json:"custom_currency_exchange_rate"` // CUSTOM 时：1 美元 = 多少自定义单位
	USDExchangeRate                float64 `json:"usd_exchange_rate"`             // CNY 时的汇率
	APIInfo                        []any   `json:"api_info"`
	FAQ                            []any   `json:"faq"`
	Announcements                  []any   `json:"announcements"` // 控制台公告（客服二维码兜底来源）
}

// Display 额度展示规则（与 new-api 控制台「货币与展示」一致，前端据此格式化余额 / 用量）。
// 前端只拿原始 quota + 这份规则做换算，商家改符号 / 汇率后工具自动跟随。
type Display struct {
	QuotaPerUnit           float64 `json:"quotaPerUnit"`
	QuotaDisplayType       string  `json:"quotaDisplayType"`
	CustomCurrencySymbol   string  `json:"customCurrencySymbol"`
	CustomCurrencyExchange float64 `json:"customCurrencyExchangeRate"`
	USDExchangeRate        float64 `json:"usdExchangeRate"`
}

// DisplayFromStatus 由 /api/status 生成展示规则；字段缺省时按 new-api 默认值兜底。
func DisplayFromStatus(st *StatusData) Display {
	d := Display{
		QuotaPerUnit:           QuotaPerUnit,
		QuotaDisplayType:       "USD",
		CustomCurrencySymbol:   "¤",
		CustomCurrencyExchange: 1,
		USDExchangeRate:        1,
	}
	if st == nil {
		return d
	}
	if st.QuotaPerUnit > 0 {
		d.QuotaPerUnit = st.QuotaPerUnit
	}
	switch st.QuotaDisplayType {
	case "USD", "CNY", "TOKENS", "CUSTOM":
		d.QuotaDisplayType = st.QuotaDisplayType
	}
	if s := strings.TrimSpace(st.CustomCurrencySymbol); s != "" {
		d.CustomCurrencySymbol = s
	}
	if st.CustomCurrencyExchangeRate > 0 {
		d.CustomCurrencyExchange = st.CustomCurrencyExchangeRate
	}
	if st.USDExchangeRate > 0 {
		d.USDExchangeRate = st.USDExchangeRate
	}
	return d
}

// LoginData POST /api/user/login 的 data。
type LoginData struct {
	AccessToken string `json:"access_token"`
	User        struct {
		ID       int    `json:"id"`
		Username string `json:"username"`
	} `json:"user"`
}

// TokenItem GET /api/token/ 列表项。
type TokenItem struct {
	ID             int    `json:"id"`
	Name           string `json:"name"`
	Key            string `json:"key"` // rc.44 列表里是打码的
	Status         int    `json:"status"`
	UnlimitedQuota bool   `json:"unlimited_quota"`
}

// ModelsData GET /v1/models 的 data（Resp.Data 已是数组本身）。
type ModelsData []struct {
	ID string `json:"id"`
}

// SelfData GET /api/user/self 的 data（只取 quota/used_quota）。
type SelfData struct {
	Quota     float64 `json:"quota"`
	UsedQuota float64 `json:"used_quota"`
}

// ---- 接口封装 ----

// Status GET /api/status
func (c *Client) Status() (*StatusData, error) {
	return c.status(3)
}

// status GET /api/status（tries 控制总尝试次数；api.Probe 用 1 快速探测）
func (c *Client) status(tries int) (*StatusData, error) {
	r, err := c.request("GET", "/api/status", nil, nil, tries)
	if err != nil {
		return nil, err
	}
	if !r.Success {
		return nil, fmt.Errorf("服务器状态异常：%s", r.Message)
	}
	var d StatusData
	if err := json.Unmarshal(r.Data, &d); err != nil {
		return nil, fmt.Errorf("状态数据解析失败：%v", err)
	}
	return &d, nil
}

// Notice GET /api/notice → 公告文本（后台"公告"设置）。
// 尽力而为：调用方对错误自行兜底（工具里取不到就不显示公告）。
func (c *Client) Notice() (string, error) {
	r, err := c.request("GET", "/api/notice", nil, nil, 1)
	if err != nil {
		return "", err
	}
	if !r.Success {
		return "", fmt.Errorf("公告读取失败：%s", r.Message)
	}
	var s string
	if err := json.Unmarshal(r.Data, &s); err != nil {
		return "", fmt.Errorf("公告解析失败：%v", err)
	}
	return strings.TrimSpace(s), nil
}

// Register POST /api/user/register
// 返回 (registered bool, message string)：registered=false 且 message 匹配"已存在"模式时表示手机号已注册过。
func (c *Client) Register(username, password string) (bool, string, error) {
	r, err := c.request("POST", "/api/user/register", map[string]any{
		"username":          username,
		"password":          password,
		"password2":         password,
		"verification_code": "",
	}, nil, 3)
	if err != nil {
		return false, "", err
	}
	return r.Success, r.Message, nil
}

// alreadyExistsReg 注册失败的"已存在"模糊匹配（兼容中文与英文 "Username already exists"）。
// 注意不要放宽到裸 "name"——任何含 name 的英文错误都会被误判成"已注册"。
var alreadyExistsReg = regexp.MustCompile(`已存在|已注册|重复|already exists|exist`)

// AlreadyExists 判断注册失败信息是否为"用户名已存在"。
func AlreadyExists(msg string) bool {
	return alreadyExistsReg.MatchString(msg)
}

// Login POST /api/user/login（tries=2，与 PS 一致）
func (c *Client) Login(username, password string) (*LoginData, error) {
	r, code, err := c.do("POST", "/api/user/login", map[string]any{
		"username": username,
		"password": password,
	}, nil, 2)
	if code == 429 {
		return nil, ErrRateLimited
	}
	if err != nil {
		return nil, err
	}
	if r.Success && len(r.Data) > 0 {
		var d LoginData
		if err := json.Unmarshal(r.Data, &d); err == nil && d.AccessToken != "" {
			return &d, nil
		}
	}
	em := r.Message
	if em == "" {
		em = "未知错误"
	}
	return nil, fmt.Errorf("%s", em)
}

// topupBackoff 限流重试的退避等待（attempt 为已尝试次数，1 → 3s、2 → 6s；测试可替换）。
var topupBackoff = func(attempt int) { time.Sleep(time.Duration(3*attempt) * time.Second) }

// topupTries 兑换的限流重试上限（含首次）。
const topupTries = 3

// Topup POST /api/user/topup，返回到账 quota。兼容旧签名，见 TopupEx。
func (c *Client) Topup(jwt, uid, code string) (float64, string, error) {
	r := c.TopupEx(jwt, uid, code)
	return r.Quota, r.Msg, r.Err
}

// TopupResult 一次兑换（含内部重试）的结果。
type TopupResult struct {
	Quota float64 // 到账 quota（成功时）
	Msg   string  // 业务失败信息（服务器明确拒绝）
	Err   error   // 网络 / 限流错误
	// Uncertain 有一次请求已经发出去但没拿到响应（超时、连接被代理断开等）。
	// 这种情况下服务器可能已经扣码到账，之后的重试会撞"已被使用"，不能直接判失败，
	// 上层要用余额或充值记录复核。
	Uncertain bool
	// LostErr 那次"发出去没回音"的网络错误（Uncertain 时有值，供日志排查）
	LostErr error
}

// TopupEx 兑换，自己管理重试（不用 do 的传输层重试，才能知道哪次请求"发出去但没回音"）：
//   - 429 两种形态（网关纯文本 / 业务 JSON）退避 3s、6s 重试；
//   - 传输层错误（超时 / 断连）等 2s 重试，并标记 Uncertain；
//   - 服务器明确拒绝（200 + success=false）立即返回。
func (c *Client) TopupEx(jwt, uid, code string) TopupResult {
	body := map[string]any{"key": code}
	var out TopupResult
	for attempt := 0; attempt < topupTries; attempt++ {
		if attempt > 0 {
			topupBackoff(attempt) // 3s, 6s
		}
		r, status, err := c.do("POST", "/api/user/topup", body, authHeaders(jwt, uid), 1)
		if err != nil {
			if status == http.StatusTooManyRequests {
				out.Err = fmt.Errorf("服务器限流（HTTP 429），已自动重试仍未成功，请稍后再试")
				continue
			}
			if status == 0 || status >= 500 {
				out.Uncertain = true // 请求可能已到达服务器（超时 / 断连 / 网关 502、504）
				out.Err, out.LostErr = err, err
				continue
			}
			out.Err = err
			return out
		}
		if !r.Success {
			if status == http.StatusTooManyRequests {
				out.Err = fmt.Errorf("服务器限流（HTTP 429），已自动重试仍未成功，请稍后再试")
				continue
			}
			out.Msg, out.Err = r.Message, nil
			return out
		}
		_ = json.Unmarshal(r.Data, &out.Quota)
		out.Msg, out.Err = "", nil
		return out
	}
	return out
}

// LatestTopupLogID 本账号最新一条充值记录的 ID（GET /api/log/self?type=1，没有记录返回 0）。
// 兑换前后各取一次，ID 变大就说明这次兑换已到账：new-api 兑换成功会写一条"通过兑换码充值"的日志。
// 用日志 ID 比较而不用时间，避免用户电脑时钟不准。
func (c *Client) LatestTopupLogID(jwt, uid string) (int64, error) {
	r, err := c.request("GET", "/api/log/self?p=1&page_size=10&type=1", nil, authHeaders(jwt, uid), 2)
	if err != nil {
		return 0, err
	}
	if !r.Success {
		return 0, fmt.Errorf("读取充值记录失败：%s", r.Message)
	}
	type logItem struct {
		ID   int64 `json:"id"`
		Type int   `json:"type"`
	}
	var items []logItem
	var page struct {
		Items []logItem `json:"items"`
	}
	if err := json.Unmarshal(r.Data, &page); err == nil && page.Items != nil {
		items = page.Items
	} else if err := json.Unmarshal(r.Data, &items); err != nil {
		return 0, fmt.Errorf("充值记录解析失败：%v", err)
	}
	var max int64
	for _, it := range items {
		if it.Type == 1 && it.ID > max {
			max = it.ID
		}
	}
	return max, nil
}

// ListTokens GET /api/token/?p=1&size=100（兼容 items[] 与 data[] 两种返回）
func (c *Client) ListTokens(jwt, uid string) ([]TokenItem, error) {
	r, err := c.request("GET", "/api/token/?p=1&size=100", nil, authHeaders(jwt, uid), 3)
	if err != nil {
		return nil, err
	}
	var items []TokenItem
	if len(r.Data) == 0 {
		return items, nil
	}
	// 先试 rc.44 分页格式 {"items":[...]}
	var page struct {
		Items []TokenItem `json:"items"`
	}
	if err := json.Unmarshal(r.Data, &page); err == nil && page.Items != nil {
		return page.Items, nil
	}
	// 再试旧格式 [...]
	if err := json.Unmarshal(r.Data, &items); err != nil {
		return nil, nil // 都不是 → 空数组（与 PS 一致不报错）
	}
	return items, nil
}

// CreateToken POST /api/token/
func (c *Client) CreateToken(jwt, uid, name string) error {
	r, err := c.request("POST", "/api/token/", map[string]any{
		"name":                 name,
		"remain_quota":         500000,
		"expired_time":         -1,
		"unlimited_quota":      true,
		"model_limits_enabled": false,
		"model_limits":         "",
		"allow_ips":            "",
		"group":                "",
	}, authHeaders(jwt, uid), 3)
	if err != nil {
		return err
	}
	if !r.Success {
		return fmt.Errorf("创建令牌失败：%s", r.Message)
	}
	return nil
}

// TokenKey POST /api/token/:id/key → 完整 key（sk- 前缀）
func (c *Client) TokenKey(jwt, uid string, tokenID int) (string, error) {
	r, err := c.request("POST", fmt.Sprintf("/api/token/%d/key", tokenID), nil, authHeaders(jwt, uid), 3)
	if err != nil {
		return "", err
	}
	if !r.Success || len(r.Data) == 0 {
		return "", fmt.Errorf("读取密钥失败，请联系客服")
	}
	var d struct {
		Key string `json:"key"`
	}
	if err := json.Unmarshal(r.Data, &d); err != nil || d.Key == "" {
		return "", fmt.Errorf("读取密钥失败，请联系客服")
	}
	return "sk-" + d.Key, nil
}

// Self GET /api/user/self → (余额 quota, 累计已用)（取不到按 0，不阻断）。
func (c *Client) Self(jwt, uid string) (float64, float64) {
	q, u, _ := c.SelfOK(jwt, uid)
	return q, u
}

// SelfOK GET /api/user/self → (余额 quota, 累计已用, error)。
// 与 Self 的区别：失败带错误返回。流程做余额前后差复核时必须用这个，
// 否则「快照取失败=0」会被误当成真实余额 0，把无关的余额增长误判成兑换到账。
func (c *Client) SelfOK(jwt, uid string) (float64, float64, error) {
	r, err := c.request("GET", "/api/user/self", nil, authHeaders(jwt, uid), 3)
	if err != nil {
		return 0, 0, err
	}
	if !r.Success || len(r.Data) == 0 {
		return 0, 0, fmt.Errorf("读取账号余额失败：%s", r.Message)
	}
	var d SelfData
	if err := json.Unmarshal(r.Data, &d); err != nil {
		return 0, 0, fmt.Errorf("账号余额解析失败：%v", err)
	}
	return d.Quota, d.UsedQuota, nil
}

// Models GET /v1/models（Bearer sk）→ 模型 id 列表（去空、排序、去重，默认模型排第一）
func (c *Client) Models(sk string) ([]string, error) {
	r, err := c.request("GET", "/v1/models", nil, map[string]string{"Authorization": "Bearer " + sk}, 3)
	if err != nil {
		return nil, err
	}
	var d ModelsData
	if err := json.Unmarshal(r.Data, &d); err != nil {
		return nil, fmt.Errorf("没有拉到可用模型，请联系客服")
	}
	seen := map[string]bool{}
	var list []string
	for _, m := range d {
		id := strings.TrimSpace(m.ID)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		list = append(list, id)
	}
	// 排序 + 默认模型提前
	sortStrings(list)
	out := []string{}
	for _, m := range list {
		if m == DefaultModel {
			out = append(out, m)
		}
	}
	for _, m := range list {
		if m != DefaultModel {
			out = append(out, m)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("没有拉到可用模型，请联系客服")
	}
	return out, nil
}

func sortStrings(s []string) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j] < s[j-1]; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}
