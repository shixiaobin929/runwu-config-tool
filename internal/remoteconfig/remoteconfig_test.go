package remoteconfig

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"runwu-newbie-gui/internal/api"
)

// 用线上实测的 api_info 真实形状做解析回归（2026-12-03 探测 rc.44）。
func TestParseRealAPIInfoShape(t *testing.T) {
	raw := `{
	  "success": true,
	  "data": {
	    "system_name": "润物AI",
	    "api_info": [
	      {"color": "green", "description": "腾讯WorkBuddy官方安装包", "id": 1, "route": "WorkBuddy安装包", "url": "https://download.codebuddy.cn/workbuddy/setup.exe?src_fp=x"},
	      {"color": "green", "description": "Deepseek Harness官方安装包", "id": 2, "route": "DSH安装包", "url": "https://download.deepseek.com/desktop/dsh.exe"},
	      {"color": "green", "description": "智谱ZCode官方安装包", "id": 3, "route": "ZCode安装包", "url": "https://cdn-zcode.z.ai/zcode/setup.exe"}
	    ],
	    "faq": [
	      {"question": "客服", "answer": "请通过拼多多订单页联系商家客服"}
	    ]
	  }
	}`
	var resp api.Resp
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatal(err)
	}
	var st api.StatusData
	if err := json.Unmarshal(resp.Data, &st); err != nil {
		t.Fatal(err)
	}

	cfg := &Config{InstallURLs: map[string]string{}, Support: DefaultSupport}
	for _, item := range st.APIInfo {
		name, url := extractNameValue(item)
		if name == "" || url == "" {
			continue
		}
		if cid, ok := nameToClient[name]; ok {
			cfg.InstallURLs[cid] = url
		}
	}
	for _, item := range st.FAQ {
		q, a := extractQA(item)
		if q != "" && contains(q, "客服") && a != "" {
			cfg.Support = a
		}
	}

	// 新用户版只解析 wb / dsh；ZCode 条目即使后台配了也忽略（本版不提供该客户端）
	want := map[string]string{
		"wb":  "https://download.codebuddy.cn/workbuddy/setup.exe?src_fp=x",
		"dsh": "https://download.deepseek.com/desktop/dsh.exe",
	}
	for cid, u := range want {
		got, err := cfg.URL(cid)
		if err != nil || got != u {
			t.Errorf("URL(%s) = %q, %v; want %q", cid, got, err, u)
		}
	}
	if u := cfg.InstallURLs["zcode"]; u != "" {
		t.Errorf("zcode 不应被解析（本版不支持），却得到 %q", u)
	}
	if cfg.Support != "请通过拼多多订单页联系商家客服" {
		t.Errorf("Support = %q", cfg.Support)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}

func mustStatus(t *testing.T, raw string) *api.StatusData {
	t.Helper()
	var resp api.Resp
	if err := json.Unmarshal([]byte(raw), &resp); err != nil {
		t.Fatal(err)
	}
	var st api.StatusData
	if err := json.Unmarshal(resp.Data, &st); err != nil {
		t.Fatal(err)
	}
	return &st
}

// 「服务器地址」条目：路由名含契约子串即生效，尾斜杠去掉；与安装包条目互不干扰。
func TestServerOverrideFromStatus(t *testing.T) {
	st := mustStatus(t, `{
	  "success": true,
	  "data": {
	    "api_info": [
	      {"route": "WorkBuddy安装包", "url": "https://download.codebuddy.cn/workbuddy/setup.exe"},
	      {"route": "DSH安装包", "url": "https://download.deepseek.com/desktop/dsh.exe"},
	      {"route": "服务器地址", "url": "https://www.runwuai.com/"}
	    ]
	  }
	}`)
	cfg := FromStatus(st)
	if cfg.Server != "https://www.runwuai.com" {
		t.Errorf("Server = %q, want https://www.runwuai.com", cfg.Server)
	}
	if u, err := cfg.URL("dsh"); err != nil || u != "https://download.deepseek.com/desktop/dsh.exe" {
		t.Errorf("URL(dsh) = %q, %v", u, err)
	}

	// 子串匹配：路由名带前缀也认（如「最新服务地址」「服务器地址」）
	st2 := mustStatus(t, `{"success":true,"data":{"api_info":[{"route":"最新服务地址","url":"https://new.example.com"}]}}`)
	if got := FromStatus(st2).Server; got != "https://new.example.com" {
		t.Errorf("子串路由名应生效, got %q", got)
	}
	st2b := mustStatus(t, `{"success":true,"data":{"api_info":[{"route":"服务器地址","url":"https://qita.example.com"}]}}`)
	if got := FromStatus(st2b).Server; got != "https://qita.example.com" {
		t.Errorf("「服务器地址」叫法应生效, got %q", got)
	}

	// 线上实测形状（2026-12-08）：route=服务地址，url 带尾斜杠 → 去掉
	st2c := mustStatus(t, `{"success":true,"data":{"api_info":[{"color":"green","description":"润物AI服务地址","id":4,"route":"服务地址","url":"https://www.runwuai.com/"}]}}`)
	if got := FromStatus(st2c).Server; got != "https://www.runwuai.com" {
		t.Errorf("线上「服务地址」条目应解析并去尾斜杠, got %q", got)
	}

	// 单键 map 形态 {"服务器地址":"https://x"} 也要兼容
	st3 := mustStatus(t, `{"success":true,"data":{"api_info":[{"服务器地址":"https://map.example.com"}]}}`)
	if got := FromStatus(st3).Server; got != "https://map.example.com" {
		t.Errorf("单键 map 形态应生效, got %q", got)
	}

	// 非法值（非 http / 含空白）一律忽略，保持 Server 为空
	st4 := mustStatus(t, `{"success":true,"data":{"api_info":[{"route":"服务器地址","url":"ftp://bad.example.com"}]}}`)
	if got := FromStatus(st4).Server; got != "" {
		t.Errorf("非 http(s) 值应被忽略, got %q", got)
	}
	st5 := mustStatus(t, `{"success":true,"data":{"api_info":[{"route":"服务器地址","url":"https://a.com b.com"}]}}`)
	if got := FromStatus(st5).Server; got != "" {
		t.Errorf("含空白值应被忽略, got %q", got)
	}

	// 没配条目 → 空（= 连接的就是最新地址）
	st6 := mustStatus(t, `{"success":true,"data":{"api_info":[{"route":"DSH安装包","url":"https://x/y.exe"}]}}`)
	if got := FromStatus(st6).Server; got != "" {
		t.Errorf("未配置条目时 Server 应为空, got %q", got)
	}
}

// Fetch 全链：/api/status + /api/notice 一起解析（公告尽力而为）。
func TestFetchWithNotice(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"data":{
			"system_name":"润物AI",
			"api_info":[
				{"route":"DSH安装包","url":"https://download.deepseek.com/desktop/dsh.exe"},
				{"route":"服务地址","url":"https://www.runwuai.com/"}
			],
			"faq":[{"question":"客服是谁","answer":"加微信 18516895023"}]
		}}`))
	})
	mux.HandleFunc("/api/notice", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"data":"📢 公告内容"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	cfg, err := Fetch(api.New(srv.URL))
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if cfg.Server != "https://www.runwuai.com" {
		t.Errorf("Server = %q", cfg.Server)
	}
	if cfg.Notice != "📢 公告内容" {
		t.Errorf("Notice = %q", cfg.Notice)
	}
	if cfg.Support != "加微信 18516895023" {
		t.Errorf("Support = %q", cfg.Support)
	}
	if u, err := cfg.URL("dsh"); err != nil || u != "https://download.deepseek.com/desktop/dsh.exe" {
		t.Errorf("URL(dsh) = %q, %v", u, err)
	}

	// 公告接口挂了 → 不影响整体，Notice 为空
	mux2 := http.NewServeMux()
	mux2.HandleFunc("/api/status", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"data":{"api_info":[]}}`))
	})
	srv2 := httptest.NewServer(mux2)
	defer srv2.Close()
	cfg2, err := Fetch(api.New(srv2.URL))
	if err != nil || cfg2.Notice != "" {
		t.Errorf("公告失败不应影响 Fetch: %v, %q", err, cfg2.Notice)
	}
}

// 真机联调：RUNWU_LIVE=1 go test ./internal/remoteconfig -v -run Live
// 对线上 DefaultServer 验证「服务地址」条目解析与公告读取。
func TestLiveRemoteConfig(t *testing.T) {
	if os.Getenv("RUNWU_LIVE") != "1" {
		t.Skip("跳过真机联调：设置 RUNWU_LIVE=1 启用")
	}
	cfg, err := Fetch(api.New(api.DefaultServer))
	if err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	t.Logf("Server override = %q", cfg.Server)
	t.Logf("Notice = %q", cfg.Notice)
	t.Logf("Support = %q, faq=%d", cfg.Support, len(cfg.FAQ))
	t.Logf("install urls = %v", cfg.InstallURLs)
	// 服务地址条目线上已配置：解析结果应等于官方域名（去尾斜杠）
	if cfg.Server != "https://www.runwuai.com" {
		t.Errorf("Server = %q, want https://www.runwuai.com（检查后台「服务地址」条目）", cfg.Server)
	}
}

// TestSupportQRFromStatus 「客服二维码」条目解析；非 http(s) 的值忽略。
func TestSupportQRFromStatus(t *testing.T) {
	st := &api.StatusData{APIInfo: []any{
		map[string]any{"route": "客服二维码", "url": "https://img.example.com/qr.png"},
	}}
	if got := FromStatus(st).SupportQR; got != "https://img.example.com/qr.png" {
		t.Errorf("SupportQR = %q", got)
	}
	st2 := &api.StatusData{APIInfo: []any{
		map[string]any{"route": "客服二维码", "url": "qr.png"},
	}}
	if got := FromStatus(st2).SupportQR; got != "" {
		t.Errorf("非 http 地址应忽略，got %q", got)
	}
	if got := FromStatus(nil).SupportQR; got != "" {
		t.Errorf("nil status 应为空，got %q", got)
	}
}

// TestSupportQRFromAnnouncement API地址没配二维码时，从公告 Markdown 图片取（线上真实形态）。
func TestSupportQRFromAnnouncement(t *testing.T) {
	st := &api.StatusData{Announcements: []any{
		map[string]any{"content": "联系我们：18516895023     点击扫码添加-->\n![微信二维码](https://www.runwuai.com/wechat-qr.png)\n*微信扫一扫添加好友*"},
	}}
	if got := FromStatus(st).SupportQR; got != "https://www.runwuai.com/wechat-qr.png" {
		t.Errorf("SupportQR = %q", got)
	}
	// API地址条目优先于公告
	st.APIInfo = []any{map[string]any{"route": "客服二维码", "url": "https://img.example.com/a.png"}}
	if got := FromStatus(st).SupportQR; got != "https://img.example.com/a.png" {
		t.Errorf("API地址条目应优先，got %q", got)
	}
	// 与二维码无关的图片不取
	st2 := &api.StatusData{Announcements: []any{map[string]any{"content": "![活动海报](https://a.com/banner.png)"}}}
	if got := FromStatus(st2).SupportQR; got != "" {
		t.Errorf("无关图片不应命中，got %q", got)
	}
}

// TestRecommendedModelsEntry 推荐模型：URL 栏直接填列表，或 URL 栏是网址时读「描述」栏；顺序保留（第一个为默认）。
func TestRecommendedModelsEntry(t *testing.T) {
	cases := []map[string]any{
		{"route": "推荐模型", "url": "glm-5.3-flash, deepseek-v4.1-flash-1017"},
		{"route": "推荐模型", "url": "https://www.runwuai.com", "description": "glm-5.3-flash、deepseek-v4.1-flash-1017"},
		{"route": "推荐模型", "url": "", "description": "glm-5.3-flash,deepseek-v4.1-flash-1017"},
	}
	for i, c := range cases {
		got := FromStatus(&api.StatusData{APIInfo: []any{c}}).RecommendedModels
		if len(got) != 2 || got[0] != "glm-5.3-flash" || got[1] != "deepseek-v4.1-flash-1017" {
			t.Errorf("case %d: %v", i, got)
		}
	}
}
