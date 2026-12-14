// Package api 是 new-api 服务器的 HTTP 客户端。
// 行为严格对齐 runwu-lib.ps1 的 Invoke-Api：
//   - 只有传输层错误才重试（默认 3 次，间隔 2s/4s，超时 30s）
//   - 非 2xx 也要先读响应体，能解析成 JSON 就当正常返回交给上层判 success/message
package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// DefaultServer 内置首选服务器（本版本构建时的最新地址）。
// 换服务器不必改这里：后台「API地址」页加一条路由名含「服务地址」的条目即可让已发版的 exe 自动跟随；
// 这里只在"远程引导失败"时作为兜底。
const DefaultServer = "https://www.runwuai.com"

// BootstrapServers 内置引导候选（本机上次成功记录由 app 层拼在最前面）。
// 策略（2026-12 起）：老用户固定旧服务器（旧版 exe 内置旧 IP，不升级就不动），
// 新用户固定最新域名，两台互不兜底——新版 exe 不回退历史 IP，避免新用户误注册到旧机器。
func BootstrapServers() []string {
	return []string{DefaultServer}
}

// Probe 用短超时探测一台服务器：/api/status 成功即认为可用（只试 1 次，不重试）。
// 返回就绪的客户端与其状态数据，供上层复用同一次请求解析远程配置。
func Probe(server string, timeout time.Duration) (*Client, *StatusData, error) {
	c := NewTimeout(server, timeout)
	st, err := c.status(1)
	if err != nil {
		return nil, nil, err
	}
	return c, st, nil
}

// QuotaPerUnit 多少 quota = 1 美元
const QuotaPerUnit = 500000.0

// DefaultModel 默认模型（排第一位）
const DefaultModel = "deepseek-v4.1-flash-1017"

// TokenName 自动创建的 API 令牌名
const TokenName = "runwu-auto"

// Resp 是 new-api 的统一响应外壳。
type Resp struct {
	Success bool            `json:"success"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data"`
}

// Client new-api 客户端。
type Client struct {
	Server string // 不带尾斜杠
	HTTP   *http.Client
}

// New 创建客户端；server 为空用默认。
func New(server string) *Client {
	if server == "" {
		server = DefaultServer
	}
	// 去尾斜杠
	for len(server) > 0 && server[len(server)-1] == '/' {
		server = server[:len(server)-1]
	}
	return &Client{
		Server: server,
		HTTP:   &http.Client{Timeout: 30 * time.Second},
	}
}

// NewTimeout 创建短超时客户端（启动时的账号自动登录探测用，避免断网时久等）。
func NewTimeout(server string, timeout time.Duration) *Client {
	c := New(server)
	c.HTTP = &http.Client{Timeout: timeout}
	return c
}

// USD 把 quota 换算成美元（两位小数）。
func USD(quota float64) float64 {
	return float64(int64(quota/QuotaPerUnit*100+0.5)) / 100
}

// request 发一次请求（含重试）。bodyObj 为 nil 则无 body。
// headers 附加鉴权头。tries 为总尝试次数（最小 1）。
func (c *Client) request(method, path string, bodyObj any, headers map[string]string, tries int) (*Resp, error) {
	r, _, err := c.do(method, path, bodyObj, headers, tries)
	return r, err
}

// do request 的完整形态：额外返回 HTTP 状态码，供调用方区分限流（429）等特殊状态。
// 状态码语义：
//   - 传输层错误（含重试用尽）→ (nil, 0, err)
//   - body 可解析为 JSON → (resp, status, nil)——包括非 2xx：调用方结合状态码判断
//     （如 429 限流带 JSON body 的场景，问题清单 #3）
//   - 解析失败 → (nil, status, err)
func (c *Client) do(method, path string, bodyObj any, headers map[string]string, tries int) (*Resp, int, error) {
	if tries < 1 {
		tries = 3
	}
	var body []byte
	if bodyObj != nil {
		b, err := json.Marshal(bodyObj)
		if err != nil {
			return nil, 0, err
		}
		body = b
	}

	var lastErr error
	for i := 0; i < tries; i++ {
		if i > 0 {
			time.Sleep(time.Duration(2*i) * time.Second) // 2s, 4s
		}
		req, err := http.NewRequest(method, c.Server+path, bytes.NewReader(body))
		if err != nil {
			return nil, 0, err
		}
		req.Header.Set("Content-Type", "application/json")
		for k, v := range headers {
			req.Header.Set(k, v)
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			lastErr = err
			continue // 传输层错误 → 重试
		}
		raw, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		// 非 2xx：PS 的行为是先尝试解析 body，解出来就当业务响应返回（状态码一并上交）
		var r Resp
		if err := json.Unmarshal(raw, &r); err == nil {
			return &r, resp.StatusCode, nil
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return nil, resp.StatusCode, fmt.Errorf("响应解析失败（HTTP %d）", resp.StatusCode)
		}
		return nil, resp.StatusCode, fmt.Errorf("HTTP %d：%s", resp.StatusCode, truncate(string(raw), 200))
	}
	return nil, 0, fmt.Errorf("网络请求失败（已重试 %d 次）：%v", tries, lastErr)
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// authHeaders 登录后接口的双头鉴权（session cookie 对 API 路由无效）。
func authHeaders(jwt string, uid string) map[string]string {
	return map[string]string{
		"Authorization": "Bearer " + jwt,
		"New-Api-User":  uid,
	}
}
