package api

import (
	"os"
	"testing"

	"runwu-newbie-gui/internal/state"
)

// 真机联调：RUNWU_LIVE=1 go test ./internal/api -v -run Live
// 对 rc.44 真实实例跑 注册→登录→建令牌→取key→拉模型→查额度 全链（不含真实兑换码）。
func TestLiveAccountChain(t *testing.T) {
	if os.Getenv("RUNWU_LIVE") != "1" {
		t.Skip("跳过真机联调：设置 RUNWU_LIVE=1 启用")
	}
	c := New(DefaultServer)

	// 1. 状态
	st, err := c.Status()
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	t.Logf("system_name=%q register=%v turnstile=%v quota_per_unit=%v api_info=%d faq=%d",
		st.SystemName, st.RegisterEnabled, st.TurnstileCheck, st.QuotaPerUnit, len(st.APIInfo), len(st.FAQ))

	// 2. 注册（用固定测试号，重复运行走"已注册→登录"分支）
	phone := os.Getenv("RUNWU_TEST_PHONE")
	if phone == "" {
		phone = "19900000001"
	}
	if !state.ValidPhone(phone) {
		t.Fatalf("测试手机号不合法: %s", phone)
	}
	pw := state.MakePassword(phone)
	t.Logf("password rule → %s", pw)
	ok, msg, err := c.Register(phone, pw)
	if err != nil {
		t.Fatalf("Register: %v", err)
	}
	t.Logf("Register: ok=%v msg=%q", ok, msg)

	// 3. 登录
	ld, err := c.Login(phone, pw)
	if err != nil {
		t.Fatalf("Login: %v", err)
	}
	uid := itoa(ld.User.ID)
	t.Logf("Login: uid=%d token=%d字节", ld.User.ID, len(ld.AccessToken))

	// 4. 令牌：列表找 runwu-auto → 没有则建 → 再拉列表 → 取完整 key
	items, err := c.ListTokens(ld.AccessToken, uid)
	if err != nil {
		t.Fatalf("ListTokens: %v", err)
	}
	var tid int
	for _, it := range items {
		if it.Name == TokenName {
			tid = it.ID
			break
		}
	}
	if tid == 0 {
		if err := c.CreateToken(ld.AccessToken, uid, TokenName); err != nil {
			t.Fatalf("CreateToken: %v", err)
		}
		items, err = c.ListTokens(ld.AccessToken, uid)
		if err != nil {
			t.Fatalf("ListTokens(2): %v", err)
		}
		for _, it := range items {
			if it.Name == TokenName {
				tid = it.ID
				break
			}
		}
	}
	if tid == 0 {
		t.Fatal("创建密钥失败，请联系客服（列表里找不到令牌）")
	}
	key, err := c.TokenKey(ld.AccessToken, uid, tid)
	if err != nil {
		t.Fatalf("TokenKey: %v", err)
	}
	t.Logf("Token: id=%d key=%s…%s", tid, key[:6], key[len(key)-4:])

	// 5. 模型
	models, err := c.Models(key)
	if err != nil {
		t.Fatalf("Models: %v", err)
	}
	t.Logf("Models(%d): %v", len(models), models)

	// 6. 额度
	q, used := c.Self(ld.AccessToken, uid)
	t.Logf("Self quota=%v used=%v → $%.2f / $%.2f", q, used, USD(q), USD(used))
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
