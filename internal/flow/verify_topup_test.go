package flow

// 兑换报错后的余额复核兜底（问题清单 #3）：
// 接口报错（429 限流 / 响应中断后重试撞「已被使用」等）≠ 一定没到账。
// verifyTopupByBalance 用兑换前后余额差判定：到账 → 按成功继续；没到账 → 维持失败。
import (
	"net/http"
	"net/http/httptest"
	"testing"

	"runwu-newbie-gui/internal/api"
)

func withZeroVerifyWait(t *testing.T) {
	t.Helper()
	orig := topupVerifyWait
	topupVerifyWait = 0
	t.Cleanup(func() { topupVerifyWait = orig })
}

func selfServer(t *testing.T, body string, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// 余额增加 → 复核通过，到账 = 差值。
func TestVerifyTopupByBalanceRecovered(t *testing.T) {
	withZeroVerifyWait(t)
	srv := selfServer(t, `{"success":true,"message":"","data":{"quota":1500000,"used_quota":0}}`, http.StatusOK)
	d := &Deps{API: api.New(srv.URL)}

	q, ok := verifyTopupByBalance(d, "jwt", "1", 500000, true)
	if !ok {
		t.Fatal("余额增加应复核通过")
	}
	if q != 1000000 {
		t.Errorf("到账 = %v, want 1000000", q)
	}
}

// 余额没变 / 减少 → 维持失败。
func TestVerifyTopupByBalanceNotRecovered(t *testing.T) {
	withZeroVerifyWait(t)
	srv := selfServer(t, `{"success":true,"message":"","data":{"quota":500000,"used_quota":0}}`, http.StatusOK)
	d := &Deps{API: api.New(srv.URL)}

	if _, ok := verifyTopupByBalance(d, "jwt", "1", 500000, true); ok {
		t.Error("余额没变不应复核通过")
	}

	srv2 := selfServer(t, `{"success":true,"message":"","data":{"quota":100000,"used_quota":0}}`, http.StatusOK)
	d2 := &Deps{API: api.New(srv2.URL)}
	if _, ok := verifyTopupByBalance(d2, "jwt", "1", 500000, true); ok {
		t.Error("余额减少不应复核通过")
	}
}

// 兑换前快照没取到（haveBefore=false）→ 一律不复核，避免把无关余额增长误判成到账。
func TestVerifyTopupByBalanceNoBeforeSnapshot(t *testing.T) {
	withZeroVerifyWait(t)
	srv := selfServer(t, `{"success":true,"message":"","data":{"quota":999999,"used_quota":0}}`, http.StatusOK)
	d := &Deps{API: api.New(srv.URL)}

	if q, ok := verifyTopupByBalance(d, "jwt", "1", 0, false); ok || q != 0 {
		t.Errorf("无前置快照不应复核通过, got q=%v ok=%v", q, ok)
	}
}

// 复核用的余额查询本身失败 → 维持失败（不误判）。
func TestVerifyTopupByBalanceSelfError(t *testing.T) {
	withZeroVerifyWait(t)
	// HTTP 500 且 body 非 JSON → do 返回错误
	srv := selfServer(t, "boom", http.StatusInternalServerError)
	d := &Deps{API: api.New(srv.URL)}

	if _, ok := verifyTopupByBalance(d, "jwt", "1", 500000, true); ok {
		t.Error("余额查询失败不应复核通过")
	}
}
