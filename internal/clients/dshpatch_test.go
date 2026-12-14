package clients

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// 用真实用户的 desktop profile patch（2026-12-11，含用户自建的 myapi 提供商和其它插件条目）验证：
// 只改 runwu 和默认模型，其它内容不丢；旧 runwu（128K / 只有文本）体检判不一致，写入后判一致。
func TestPatchDSHProfileRealFile(t *testing.T) {
	orig, err := os.ReadFile(filepath.Join("testdata", "cordis.patch.yml"))
	if err != nil {
		t.Fatal(err)
	}
	base := "https://www.runwuai.com/v1"
	models := []string{"deepseek-v4.1-flash-1017", "glm-5.3-flash"}

	if _, _, capsOK, found, err := readDSHProfileRunwu(orig); err != nil || !found || capsOK {
		t.Fatalf("旧文件应找到 runwu 且能力不符: found=%v caps=%v err=%v", found, capsOK, err)
	}

	out, err := patchDSHProfile(orig, base, "openai-completions", models)
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	for _, keep := range []string{
		"# Your patch layer for this dsh profile", // 头部注释
		"myapi:", "MYAPI_API_KEY", // 用户自己的提供商
		"id: image-gen", "openaiCompatSizes", `"16:9":`, // 其它插件条目与引号键
		"id: llm-deepseek", "id: web-search-deepseek", "id: ui-settings-account",
	} {
		if !strings.Contains(s, keep) {
			t.Errorf("输出丢了 %q", keep)
		}
	}
	gotURL, gotModels, capsOK, found, err := readDSHProfileRunwu(out)
	if err != nil || !found || !capsOK || gotURL != base || !sameList(gotModels, models) {
		t.Fatalf("写入后读回不对: url=%s models=%v caps=%v found=%v err=%v\n%s", gotURL, gotModels, capsOK, found, err, s)
	}
	// 用户在 DSH 里选的默认模型 glm-5.3-flash（属于 runwu）应保留
	var entries []struct {
		ID     string         `yaml:"id"`
		Config map[string]any `yaml:"config"`
	}
	if err := yaml.Unmarshal(out, &entries); err != nil {
		t.Fatal(err)
	}
	ids := map[string]int{}
	for _, e := range entries {
		ids[e.ID]++
		if e.ID == "agent-default-model" && (e.Config["provider"] != "runwu" || e.Config["model"] != "glm-5.3-flash") {
			t.Errorf("默认模型不应被改: %v", e.Config)
		}
	}
	for id, n := range ids {
		if n != 1 {
			t.Errorf("条目 %s 出现 %d 次", id, n)
		}
	}
	if len(entries) != 8 {
		t.Errorf("条目数 %d，应为 8", len(entries))
	}
	// 再写一次结果不变（幂等）
	out2, _ := patchDSHProfile(out, base, "openai-completions", models)
	if string(out2) != s {
		t.Errorf("重复写入应不变")
	}
}

// 空文件 / 没有相关条目：新建 llm-pi-ai 与 agent-default-model 条目。
func TestPatchDSHProfileEmpty(t *testing.T) {
	out, err := patchDSHProfile(nil, "https://a/v1", "openai-completions", []string{"m1", "m2"})
	if err != nil {
		t.Fatal(err)
	}
	if _, models, capsOK, found, _ := readDSHProfileRunwu(out); !found || !capsOK || !sameList(models, []string{"m1", "m2"}) {
		t.Fatalf("新建失败:\n%s", out)
	}
	if !strings.Contains(string(out), "model: m1") {
		t.Errorf("默认模型应设为第一个:\n%s", out)
	}
}

// 不是条目数组的文件不碰。
func TestPatchDSHProfileRejectsNonList(t *testing.T) {
	if _, err := patchDSHProfile([]byte("a: 1\n"), "https://a/v1", "x", []string{"m"}); err == nil {
		t.Fatal("非数组应拒绝")
	}
}

// Manager 层：有 profiles/desktop 时写 patch、体检读 patch，并清掉 settings.yaml 里待导入的 runwu 段。
func TestConfigureDSHProfileManager(t *testing.T) {
	m := sandbox(t)
	env := map[string]string{}
	prevSet, prevGet := setEnvVar, getEnvVar
	setEnvVar = func(n, v string) error { env[n] = v; return nil }
	getEnvVar = func(n string) string { return env[n] }
	t.Cleanup(func() { setEnvVar, getEnvVar = prevSet, prevGet })

	base := "https://api.example.com/v1"
	// 先按老方式写一份 settings.yaml（模拟还没被 DSH 导入的旧配置），再建 profile 目录
	if err := m.Configure(DSH, ConfigParams{BaseURL: "https://old/v1", APIType: "openai-completions", SK: "sk-0", Models: testModels}); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(m.DSHProfilePatchPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if got := m.CheckFiles(DSH, base, "sk-1", testModels); got != CheckMissing {
		t.Fatalf("profile 里还没有 runwu，应为 missing，got %s", got)
	}
	if err := m.Configure(DSH, ConfigParams{BaseURL: base, APIType: "openai-completions", SK: "sk-1", Models: testModels}); err != nil {
		t.Fatal(err)
	}
	if got := m.CheckFiles(DSH, base, "sk-1", testModels); got != CheckOK {
		t.Fatalf("写入后应一致，got %s", got)
	}
	if b, _ := os.ReadFile(m.DSHSettingsPath()); strings.Contains(string(b), "runwu") {
		t.Errorf("settings.yaml 里待导入的 runwu 段应被清掉:\n%s", b)
	}
}

// 凭据文件：已有 RUNWU_API_KEY（如曾在 DSH 设置页填过）时原位替换；其它密钥、records、注释不动。
func TestSetDSHCredentialDoc(t *testing.T) {
	src := "version: 1\n\nrefs:\n  DEEPSEEK_API_KEY: sk-ds\n  # 润物AI\n  RUNWU_API_KEY: sk-old\n\nrecords:\n  llm-pi-ai/x:\n    kind: api-key\n"
	out, err := setDSHCredentialDoc([]byte(src), "RUNWU_API_KEY", "sk-new")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if v, ok := readDSHCredential(out, "RUNWU_API_KEY"); !ok || v != "sk-new" {
		t.Fatalf("新密钥没写进去:\n%s", s)
	}
	for _, keep := range []string{"DEEPSEEK_API_KEY: sk-ds", "# 润物AI", "llm-pi-ai/x:", "kind: api-key", "version: 1"} {
		if !strings.Contains(s, keep) {
			t.Errorf("丢了 %q:\n%s", keep, s)
		}
	}
	if strings.Contains(s, "sk-old") {
		t.Errorf("旧密钥应被替换:\n%s", s)
	}
	// 空文件：新建 version: 1 + refs
	out2, err := setDSHCredentialDoc(nil, "RUNWU_API_KEY", "sk-1")
	if err != nil || !strings.Contains(string(out2), "version: 1") {
		t.Fatalf("新建失败: %v\n%s", err, out2)
	}
	if v, _ := readDSHCredential(out2, "RUNWU_API_KEY"); v != "sk-1" {
		t.Errorf("新建后读不到:\n%s", out2)
	}
	// 没有 version 的旧扁平格式：不认识，不碰
	if _, err := setDSHCredentialDoc([]byte("FOO_API_KEY: x\n"), "RUNWU_API_KEY", "sk"); err != errCredLayout {
		t.Errorf("旧扁平格式应跳过，got %v", err)
	}
}

// 换账号场景：DSH 凭据文件里存着旧账号密钥。重新配置后凭据文件要换成新密钥，体检按凭据文件判断。
func TestDSHKeySwitchAccount(t *testing.T) {
	m := sandbox(t)
	env := map[string]string{}
	prevSet, prevGet := setEnvVar, getEnvVar
	setEnvVar = func(n, v string) error { env[n] = v; return nil }
	getEnvVar = func(n string) string { return env[n] }
	t.Cleanup(func() { setEnvVar, getEnvVar = prevSet, prevGet })
	if err := os.MkdirAll(filepath.Dir(m.DSHProfilePatchPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	base := "https://api.example.com/v1"
	if err := m.Configure(DSH, ConfigParams{BaseURL: base, APIType: "openai-completions", SK: "sk-old", Models: testModels}); err != nil {
		t.Fatal(err)
	}
	// 模拟：凭据文件里是旧密钥，环境变量却被别的途径改成了新密钥 → DSH 实际用旧密钥，体检必须判不一致
	env["RUNWU_API_KEY"] = "sk-new"
	if got := m.CheckFiles(DSH, base, "sk-new", testModels); got != CheckMismatch {
		t.Fatalf("凭据文件是旧密钥时应判不一致，got %s", got)
	}
	if err := m.Configure(DSH, ConfigParams{BaseURL: base, APIType: "openai-completions", SK: "sk-new", Models: testModels}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(m.DSHCredentialsPath())
	if v, _ := readDSHCredential(b, "RUNWU_API_KEY"); v != "sk-new" {
		t.Errorf("凭据文件应换成新密钥")
	}
	if got := m.CheckFiles(DSH, base, "sk-new", testModels); got != CheckOK {
		t.Errorf("重新配置后应一致，got %s", got)
	}
}
