// Package remoteconfig 从 new-api 的公开接口里解析商家维护的远程配置：
//   - api_info（后台"控制台内容-API地址"）：放客户端安装包直链，
//     约定条目名称：DSH安装包 / WorkBuddy安装包（新用户版不含 ZCode）
//   - api_info 条目「服务地址」（路由名含"服务地址/服务器地址"均可）：
//     客户端实际连接的服务器基地址（换服务器免改代码）
//   - api_info 条目「客服二维码」：客服微信二维码图片直链（联系客服弹窗用，v0.3）；
//     没配时退回控制台公告里的 Markdown 二维码图片
//   - faq（后台"控制台内容-常见问答"）：放客服话术等文案（二维码取不到时的兜底）
//   - /api/notice（后台"公告"设置）：公告文本，前端欢迎/表单页顶部展示
//
// 注意：条目名称是契约，后台改名 GUI 就找不到。
package remoteconfig

import (
	"fmt"
	"regexp"
	"strings"

	"runwu-newbie-gui/internal/api"
)

// Config 远程配置。
type Config struct {
	// InstallURLs 客户端 id → 安装包直链（dsh / wb）
	InstallURLs map[string]string
	// Support 客服话术（faq 里问题含"客服"的那条答案；找不到用内置默认）
	Support string
	// FAQ 原样透传给前端帮助页
	FAQ []QA
	// RecommendedModels 推荐模型白名单（api_info 条目"推荐模型"，逗号/顿号/空格分隔）。
	// 有值时客户端只写入这些模型（与账号可用模型取交集），按这里的顺序写入，第一个为默认模型；
	// 为空时写全部可用模型（默认模型见 api.DefaultModel）。
	// 这样换默认模型 / 调整列表只需改后台配置，不用重新发版。
	RecommendedModels []string
	// Server 服务器地址覆盖（api_info 条目「服务地址」的 URL，去尾斜杠）。
	// 客户端实际连接的服务器 = 本字段（可达时）；为空表示"当前连接的就是最新地址"。
	// 换服务器 / 回滚只需改后台配置，已发版的 exe 下次启动自动跟随。
	Server string
	// SupportQR 客服微信二维码图片直链（api_info 条目「客服二维码」）。空 = 未配置。
	// 换客服微信只需改后台条目，不用重新打包。
	SupportQR string
	// Notice 公告文本（v0.3 起工具不再展示，字段保留兼容）（GET /api/notice，后台"公告"设置）。空 = 未配置不显示。
	// 商家改公告后用户重开工具即生效，免发版。
	Notice string
}

// ServerKeyName 服务器地址条目的约定路由名子串（后台"API地址"页的"路由"列）。
const ServerKeyName = "服务地址"

// SupportQRKeyName 客服二维码条目的约定路由名子串。
const SupportQRKeyName = "客服二维码"

// isSupportQRName 条目路由名是否为客服二维码条目（「客服二维码」「微信二维码」「客服微信」都认）。
func isSupportQRName(name string) bool {
	return strings.Contains(name, SupportQRKeyName) || strings.Contains(name, "二维码") || strings.Contains(name, "客服微信")
}

// reMDImage Markdown 图片：![说明](地址)
var reMDImage = regexp.MustCompile(`!\[([^\]]*)\]\(\s*(https?://[^\s)]+)\s*\)`)

// qrFromMarkdown 从公告 Markdown 里找客服二维码图片地址；找不到返回空串。
func qrFromMarkdown(md string) string {
	for _, m := range reMDImage.FindAllStringSubmatch(md, -1) {
		alt, u := m[1], m[2]
		l := strings.ToLower(alt + " " + u)
		if strings.Contains(l, "二维码") || strings.Contains(l, "微信") || strings.Contains(l, "客服") ||
			strings.Contains(l, "qr") || strings.Contains(l, "wechat") || strings.Contains(l, "weixin") {
			return u
		}
	}
	return ""
}

// isServerKeyName 条目路由名是否为服务器地址条目。
// 兼容「服务地址」与「服务器地址」两种叫法——注意「服务器地址」不含连续子串「服务地址」，需并列判断。
func isServerKeyName(name string) bool {
	return strings.Contains(name, "服务地址") || strings.Contains(name, "服务器地址")
}

// QA 一条常见问答。
type QA struct {
	Q string
	A string
}

// 条目约定名称 → 客户端 id
var nameToClient = map[string]string{
	"DSH安装包":       "dsh",
	"WorkBuddy安装包": "wb",
}

// DefaultSupport 内置兜底客服话术
const DefaultSupport = "请通过拼多多订单页联系商家客服"

// Fetch 拉取并解析远程配置。服务器可达但条目没配时返回空 InstallURLs（不算错误）。
// 公告尽力而为：/api/notice 取不到不算整体失败。
func Fetch(c *api.Client) (*Config, error) {
	st, err := c.Status()
	if err != nil {
		return nil, err
	}
	cfg := FromStatus(st)
	cfg.Notice, _ = c.Notice()
	return cfg, nil
}

// FromStatus 从已拉取的 /api/status 数据解析远程配置。
// app 启动探测时已拿到一次 status，用本函数避免重复请求。
func FromStatus(st *api.StatusData) *Config {
	cfg := &Config{InstallURLs: map[string]string{}, Support: DefaultSupport}
	if st == nil {
		return cfg
	}

	// ---- api_info：条目形状自适应 ----
	// 兼容：{"名称":"url"} 单键 map；{"name/title","value/url/link"} 对象
	for _, item := range st.APIInfo {
		name, url := extractNameValue(item)
		// 推荐模型：值是模型列表，不是网址。后台「API地址」的 URL 栏如果只允许填网址，
		// 就把列表写在「描述」栏（URL 栏随便填个网址）；URL 栏不是网址时直接用 URL 栏。
		if strings.Contains(name, "推荐模型") {
			v := url
			if v == "" || strings.HasPrefix(v, "http://") || strings.HasPrefix(v, "https://") {
				v = descriptionOf(item)
			}
			if ms := splitModels(v); len(ms) > 0 {
				cfg.RecommendedModels = ms
			}
			continue
		}
		if name == "" || url == "" {
			continue
		}
		if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
			continue
		}
		if cid, ok := nameToClient[name]; ok {
			cfg.InstallURLs[cid] = url
		}
		if isServerKeyName(name) {
			if u := normalizeServer(url); u != "" {
				cfg.Server = u
			}
		}
		if isSupportQRName(name) && cfg.SupportQR == "" {
			cfg.SupportQR = url
		}
	}

	// ---- 客服二维码兜底：API地址里没配时，从控制台公告的 Markdown 图片里找 ----
	// 例：![微信二维码](https://www.runwuai.com/wechat-qr.png)。只认图片说明或地址里带"二维码/微信/客服/qr"的。
	if cfg.SupportQR == "" {
		for _, item := range st.Announcements {
			m, _ := item.(map[string]any)
			if m == nil {
				continue
			}
			if u := qrFromMarkdown(asString(m["content"])); u != "" {
				cfg.SupportQR = u
				break
			}
		}
	}

	// ---- faq：问答对形状自适应 ----
	for _, item := range st.FAQ {
		q, a := extractQA(item)
		if q == "" {
			continue
		}
		cfg.FAQ = append(cfg.FAQ, QA{Q: q, A: a})
		if strings.Contains(q, "客服") && strings.TrimSpace(a) != "" {
			cfg.Support = strings.TrimSpace(a)
		}
	}
	return cfg
}

// normalizeServer 服务器地址规整与校验：去首尾空白与尾斜杠；含内部空白或非 http(s) 视为无效。
func normalizeServer(u string) string {
	u = strings.TrimSpace(u)
	if u == "" || strings.IndexFunc(u, func(r rune) bool {
		return r == ' ' || r == '\t' || r == '\r' || r == '\n'
	}) >= 0 {
		return ""
	}
	if !strings.HasPrefix(u, "http://") && !strings.HasPrefix(u, "https://") {
		return ""
	}
	return strings.TrimRight(u, "/")
}

// URL 未配置时的报错文案
func (c *Config) URL(clientID string) (string, error) {
	u := c.InstallURLs[clientID]
	if u == "" {
		return "", fmt.Errorf("该客户端的下载地址还没配置，请联系客服获取安装包")
	}
	return u, nil
}

// splitModels 把 "a,b、c d" 拆成模型 id 列表（去空去重）。
func splitModels(v string) []string {
	fields := strings.FieldsFunc(v, func(r rune) bool {
		return r == ',' || r == '，' || r == '、' || r == ' ' || r == '	' || r == ';' || r == '；'
	})
	seen := map[string]bool{}
	var out []string
	for _, f := range fields {
		f = strings.TrimSpace(f)
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		out = append(out, f)
	}
	return out
}

func asString(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func extractNameValue(item any) (name, value string) {
	m, _ := item.(map[string]any)
	if m == nil {
		return "", ""
	}
	// 形如 {"名称":"url"} 的单键 map
	if len(m) == 1 {
		for k, v := range m {
			return strings.TrimSpace(k), asString(v)
		}
	}
	// 对象形态：route/name/title + value/url/link（实测 new-api rc.44 为 route + url）
	name = asString(m["route"])
	if name == "" {
		name = asString(m["name"])
	}
	if name == "" {
		name = asString(m["title"])
	}
	value = asString(m["value"])
	if value == "" {
		value = asString(m["url"])
	}
	if value == "" {
		value = asString(m["link"])
	}
	return name, value
}

// descriptionOf 条目的「描述」栏（new-api API地址条目的 description 字段）。
func descriptionOf(item any) string {
	m, _ := item.(map[string]any)
	return asString(m["description"])
}

func extractQA(item any) (q, a string) {
	m, _ := item.(map[string]any)
	if m == nil {
		return "", ""
	}
	q = asString(m["question"])
	if q == "" {
		q = asString(m["q"])
	}
	if q == "" && len(m) == 1 {
		for k, v := range m {
			q = strings.TrimSpace(k)
			a = asString(v)
			return q, a
		}
	}
	a = asString(m["answer"])
	if a == "" {
		a = asString(m["a"])
	}
	return q, a
}
