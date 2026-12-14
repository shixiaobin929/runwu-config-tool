package api

// 兑换接口的 429 限流处理（问题清单 #3）：
//   - 429 两种形态（网关纯文本 / 业务 JSON body）都要退避重试；
//   - 重试用尽仍 429 → 返回限流错误（上层 flow 用余额差复核兜底）；
//   - 普通业务失败（200 + success=false）不触发限流重试。
// 全部用本地 httptest 假服务器，不触碰真实服务器、不消耗任何兑换码。
import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func withFastBackoff(t *testing.T) {
	t.Helper()
	orig := topupBackoff
	topupBackoff = func(int) {} // 测试不等待
	t.Cleanup(func() { topupBackoff = orig })
}

// 429（JSON 形态）重试两轮后成功。
func TestTopup429JSONRetryThenSuccess(t *testing.T) {
	withFastBackoff(t)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls < 3 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"success":false,"message":"请求过于频繁，请稍后再试"}`))
			return
		}
		_, _ = w.Write([]byte(`{"success":true,"message":"","data":500000}`))
	}))
	defer srv.Close()

	quota, msg, err := New(srv.URL).Topup("jwt", "1", "TESTCODE")
	if err != nil || msg != "" {
		t.Fatalf("重试后应成功: quota=%v msg=%q err=%v", quota, msg, err)
	}
	if quota != 500000 {
		t.Errorf("quota = %v, want 500000", quota)
	}
	if calls != 3 {
		t.Errorf("应重试到第 3 次成功, calls = %d", calls)
	}
}

// 429（网关纯文本形态）重试后成功。
func TestTopup429TextRetryThenSuccess(t *testing.T) {
	withFastBackoff(t)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 2 {
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte("Too Many Requests"))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"message":"","data":1000000}`))
	}))
	defer srv.Close()

	quota, msg, err := New(srv.URL).Topup("jwt", "1", "TESTCODE")
	if err != nil || msg != "" {
		t.Fatalf("纯文本 429 重试后应成功: quota=%v msg=%q err=%v", quota, msg, err)
	}
	if quota != 1000000 {
		t.Errorf("quota = %v, want 1000000", quota)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
}

// 重试用尽仍 429 → 返回限流错误（不误报成兑换码问题）。
func TestTopup429Exhausted(t *testing.T) {
	withFastBackoff(t)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"success":false,"message":"请求过于频繁"}`))
	}))
	defer srv.Close()

	quota, msg, err := New(srv.URL).Topup("jwt", "1", "TESTCODE")
	if err == nil {
		t.Fatalf("持续 429 应返回错误: quota=%v msg=%q err=%v", quota, msg, err)
	}
	if msg != "" {
		t.Errorf("限流错误不应走业务消息通道, msg = %q", msg)
	}
	if !strings.Contains(err.Error(), "429") {
		t.Errorf("错误应标明限流: %v", err)
	}
	if calls != topupTries {
		t.Errorf("应尝试 %d 次, calls = %d", topupTries, calls)
	}
}

// 普通业务失败（200 + success=false）不做限流重试，原样返回消息。
func TestTopupBusinessFailureNoRetry(t *testing.T) {
	withFastBackoff(t)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":false,"message":"兑换码已被使用"}`))
	}))
	defer srv.Close()

	quota, msg, err := New(srv.URL).Topup("jwt", "1", "TESTCODE")
	if err != nil || msg != "兑换码已被使用" {
		t.Fatalf("业务失败应返回消息: quota=%v msg=%q err=%v", quota, msg, err)
	}
	if calls != 1 {
		t.Errorf("业务失败不应重试, calls = %d", calls)
	}
}

// SelfOK：成功带数据；业务失败/解析失败返回错误（供流程做可靠的余额前后差复核）。
func TestSelfOK(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/user/self", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("New-Api-User") != "1" {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"success":false,"message":"无权登录"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"message":"","data":{"quota":1500000,"used_quota":250000}}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := New(srv.URL)
	q, u, err := c.SelfOK("jwt", "1")
	if err != nil {
		t.Fatalf("SelfOK: %v", err)
	}
	if q != 1500000 || u != 250000 {
		t.Errorf("quota/used = %v/%v, want 1500000/250000", q, u)
	}
	// 业务失败 → 错误返回（而不是静默按 0，导致余额复核误判）
	if _, _, err := c.SelfOK("jwt", "2"); err == nil {
		t.Error("success=false 应返回错误")
	}
	// Self 兜底形态不受影响
	if q, u := c.Self("jwt", "2"); q != 0 || u != 0 {
		t.Errorf("Self 失败应按 0 兜底, got %v/%v", q, u)
	}
}

// do：非 2xx 且 body 可解析时状态码应原样上交（Topup 区分限流依赖这一点）。
func TestDoPassesStatusForJSONBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		fmt.Fprint(w, `{"success":false,"message":"forbidden"}`)
	}))
	defer srv.Close()

	r, status, err := New(srv.URL).do("POST", "/api/user/topup", map[string]any{"key": "X"}, nil, 1)
	if err != nil || r == nil {
		t.Fatalf("JSON body 的非 2xx 应作为业务响应返回: %v, %v", r, err)
	}
	if status != http.StatusForbidden {
		t.Errorf("status = %d, want 403", status)
	}
}

// 第一次请求发出后连接被断开（服务器其实已处理），重试撞"已被使用"：必须标记 Uncertain，交给上层复核。
func TestTopupUncertainAfterDisconnect(t *testing.T) {
	withFastBackoff(t)
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			hj, _ := w.(http.Hijacker)
			conn, _, _ := hj.Hijack()
			_ = conn.Close() // 模拟代理断连：服务器处理了，客户端没收到响应
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":false,"message":"Redemption failed, please try again later"}`))
	}))
	defer srv.Close()
	r := New(srv.URL).TopupEx("jwt", "1", "TESTCODE")
	if !r.Uncertain || r.Msg == "" {
		t.Fatalf("应标记 Uncertain 并带回业务信息: %+v", r)
	}
}

// 充值记录：兼容分页对象与数组两种 data 形态，只取 type=1 的最大 ID。
func TestLatestTopupLogID(t *testing.T) {
	for _, body := range []string{
		`{"success":true,"data":{"items":[{"id":7,"type":1},{"id":9,"type":2},{"id":5,"type":1}],"total":3}}`,
		`{"success":true,"data":[{"id":7,"type":1},{"id":9,"type":2}]}`,
	} {
		b := body
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.Contains(r.URL.RawQuery, "type=1") {
				t.Errorf("应只查充值记录: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(b))
		}))
		id, err := New(srv.URL).LatestTopupLogID("jwt", "1")
		srv.Close()
		if err != nil || id != 7 {
			t.Errorf("id=%d err=%v, want 7", id, err)
		}
	}
}
