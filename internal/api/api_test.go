package api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func statusHandler(name string) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"message":"","data":{"system_name":"` + name + `","quota_per_unit":500000}}`))
	})
	return mux
}

// Probe：/api/status 成功 → 返回就绪客户端与状态数据；坏地址 → 报错。
func TestProbe(t *testing.T) {
	srv := httptest.NewServer(statusHandler("润物AI"))
	defer srv.Close()

	c, st, err := Probe(srv.URL, 2*time.Second)
	if err != nil {
		t.Fatalf("Probe: %v", err)
	}
	if c.Server != srv.URL {
		t.Errorf("Server = %q, want %q", c.Server, srv.URL)
	}
	if st == nil || st.SystemName != "润物AI" {
		t.Errorf("SystemName = %v, want 润物AI", st)
	}

	// 尾斜杠规整
	c2, _, err := Probe(srv.URL+"/", 2*time.Second)
	if err != nil || c2.Server != srv.URL {
		t.Errorf("尾斜杠应被去掉: %q, %v", c2.Server, err)
	}

	// 不可达 → 1 次尝试即返回错误（不重试 3 次，探测要快）
	if _, _, err := Probe("http://127.0.0.1:1", 300*time.Millisecond); err == nil {
		t.Error("不可达地址应返回错误")
	}
}

// BootstrapServers：只有最新域名一个候选（两台服务器互不兜底；旧版 exe 固定旧 IP 服务老用户）。
func TestBootstrapServers(t *testing.T) {
	got := BootstrapServers()
	if len(got) != 1 {
		t.Fatalf("应只有 1 个候选（不回退历史 IP）, got %v", got)
	}
	if got[0] != DefaultServer {
		t.Errorf("候选[0] 应为 DefaultServer, got %q", got[0])
	}
	if got[0] != "https://www.runwuai.com" {
		t.Errorf("候选[0] = %q, want https://www.runwuai.com", got[0])
	}
}

// Notice：/api/notice 公告文本解析（后台"公告"设置）。
func TestNotice(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/notice", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"success":true,"message":"","data":"联系我们：18516895023\n有任何问题，第一时间加微信~~~"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	c := New(srv.URL)
	n, err := c.Notice()
	if err != nil {
		t.Fatalf("Notice: %v", err)
	}
	if n != "联系我们：18516895023\n有任何问题，第一时间加微信~~~" {
		t.Errorf("Notice = %q", n)
	}

	// 失败接口 → 返回错误（调用方兜底为空）
	mux2 := http.NewServeMux()
	mux2.HandleFunc("/api/notice", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":false,"message":"boom"}`))
	})
	srv2 := httptest.NewServer(mux2)
	defer srv2.Close()
	if _, err := New(srv2.URL).Notice(); err == nil {
		t.Error("success=false 应返回错误")
	}
}

// TestLoginRateLimited 登录被限流（线上实测 429 + 空 body）应返回 ErrRateLimited，不能当成密码错误。
func TestLoginRateLimited(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Retry-After", "546")
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer srv.Close()
	_, err := New(srv.URL).Login("13800000000", "x")
	if !IsRateLimited(err) {
		t.Fatalf("应识别为限流，got %v", err)
	}
}
