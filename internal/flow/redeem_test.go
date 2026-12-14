package flow

// 兑换误报失败的回归（2026-12-11 实测）：第一次兑换请求服务器已处理、响应被代理断开，
// 重试撞"Redemption failed"，兑换前余额快照也没取到。必须靠充值记录确认已到账，不能报"兑换码无效"。
import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"runwu-newbie-gui/internal/api"
)

func TestRedeemConfirmedByTopupLog(t *testing.T) {
	withZeroVerifyWait(t)
	topups, logCalls := 0, 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/user/self"):
			w.WriteHeader(http.StatusBadGateway) // 余额一直取不到
			_, _ = w.Write([]byte("bad gateway"))
		case strings.HasPrefix(r.URL.Path, "/api/log/self"):
			logCalls++
			if logCalls == 1 {
				_, _ = w.Write([]byte(`{"success":true,"data":{"items":[{"id":3,"type":1}]}}`))
			} else {
				_, _ = w.Write([]byte(`{"success":true,"data":{"items":[{"id":8,"type":1},{"id":3,"type":1}]}}`))
			}
		case r.URL.Path == "/api/user/topup":
			topups++
			if topups == 1 {
				hj, _ := w.(http.Hijacker)
				conn, _, _ := hj.Hijack()
				_ = conn.Close()
				return
			}
			_, _ = w.Write([]byte(`{"success":false,"message":"Redemption failed, please try again later"}`))
		}
	}))
	defer srv.Close()
	d := &Deps{API: api.New(srv.URL), Em: &fakeEmitter{}}
	r := redeem(d, "jwt", "1", "abc123")
	if !r.ok || r.how != "log" {
		t.Fatalf("应按充值记录确认已到账: %+v", r)
	}
}

// 服务器明确拒绝、余额和充值记录都没变化：判失败，带回服务器信息。
func TestRedeemRealFailure(t *testing.T) {
	withZeroVerifyWait(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/user/self"):
			_, _ = w.Write([]byte(`{"success":true,"data":{"quota":100,"used_quota":0}}`))
		case strings.HasPrefix(r.URL.Path, "/api/log/self"):
			_, _ = w.Write([]byte(`{"success":true,"data":{"items":[{"id":3,"type":1}]}}`))
		default:
			_, _ = w.Write([]byte(`{"success":false,"message":"Redemption failed, please try again later"}`))
		}
	}))
	defer srv.Close()
	d := &Deps{API: api.New(srv.URL), Em: &fakeEmitter{}}
	r := redeem(d, "jwt", "1", "abc123")
	if r.ok || r.msg == "" {
		t.Fatalf("应判失败: %+v", r)
	}
}
