package clients

import (
	"os"
	"strings"
	"testing"
)

// 体检：写入后立即体检应一致；换密钥 / 地址 / 模型应判不一致；没写过判未配置。
func TestCheckWB(t *testing.T) {
	m := sandbox(t)
	base := "https://api.example.com/v1"
	if got := m.CheckFiles(WB, base, "sk-1", testModels); got != CheckMissing {
		t.Fatalf("未写入应为 missing，got %s", got)
	}
	if err := m.Configure(WB, ConfigParams{BaseURL: base, SK: "sk-1", Models: testModels}); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		base, sk string
		models   []string
		want     string
	}{
		{base, "sk-1", testModels, CheckOK},
		{base, "sk-1", nil, CheckOK},
		{base, "sk-2", testModels, CheckMismatch},
		{"https://other.example.com/v1", "sk-1", testModels, CheckMismatch},
		{base, "sk-1", testModels[:1], CheckMismatch},
	}
	for i, c := range cases {
		if got := m.CheckFiles(WB, c.base, c.sk, c.models); got != c.want {
			t.Errorf("case %d: got %s want %s", i, got, c.want)
		}
	}
}

func TestCheckDSH(t *testing.T) {
	m := sandbox(t)
	env := map[string]string{}
	prevSet, prevGet := setEnvVar, getEnvVar
	setEnvVar = func(n, v string) error { env[n] = v; return nil }
	getEnvVar = func(n string) string { return env[n] }
	t.Cleanup(func() { setEnvVar, getEnvVar = prevSet, prevGet })

	base := "https://api.example.com/v1"
	if got := m.CheckFiles(DSH, base, "sk-1", testModels); got != CheckMissing {
		t.Fatalf("未写入应为 missing，got %s", got)
	}
	if err := m.Configure(DSH, ConfigParams{BaseURL: base, APIType: "openai-completions", SK: "sk-1", Models: testModels}); err != nil {
		t.Fatal(err)
	}
	if got := m.CheckFiles(DSH, base, "sk-1", testModels); got != CheckOK {
		t.Fatalf("写入后应一致，got %s", got)
	}
	if got := m.CheckFiles(DSH, base, "sk-2", testModels); got != CheckMismatch {
		t.Errorf("密钥不同应不一致，got %s", got)
	}
	rev := []string{testModels[1], testModels[0]}
	if got := m.CheckFiles(DSH, base, "sk-1", rev); got != CheckMismatch {
		t.Errorf("默认模型不同应不一致，got %s", got)
	}
}

// 旧版写入的配置（上下文 128K、只有文本）要判不一致，复购时引导用户更新到 512K + 图片。
func TestCheckOldCapsMismatch(t *testing.T) {
	m := sandbox(t)
	base := "https://api.example.com/v1"
	old := `[{"id":"a","name":"a","vendor":"runwu","apiKey":"sk-1","url":"` + base + `/chat/completions","maxInputTokens":128000,"supportsToolCall":true,"supportsImages":false}]`
	if err := WriteTextNoBOM(m.WBModelsPath(), old); err != nil {
		t.Fatal(err)
	}
	if got := m.CheckFiles(WB, base, "sk-1", []string{"a"}); got != CheckMismatch {
		t.Errorf("WB 旧能力应不一致，got %s", got)
	}

	env := map[string]string{"RUNWU_API_KEY": "sk-1"}
	prevGet := getEnvVar
	getEnvVar = func(n string) string { return env[n] }
	t.Cleanup(func() { getEnvVar = prevGet })
	oldDSH := "llm-pi-ai:\r\n  providers:\r\n    runwu:\r\n      apiKeyEnv: RUNWU_API_KEY\r\n      baseURL: " + base +
		"\r\n      models:\r\n        - id: a\r\n          name: a\r\n          input: [ text ]\r\nagent-default-model:\r\n  provider: runwu\r\n  model: a\r\n"
	if err := WriteTextNoBOM(m.DSHSettingsPath(), oldDSH); err != nil {
		t.Fatal(err)
	}
	if got := m.CheckFiles(DSH, base, "sk-1", []string{"a"}); got != CheckMismatch {
		t.Errorf("DSH 旧能力应不一致，got %s", got)
	}
}

// 新写入的模型条目带 512K 上下文和图片输入。
func TestWriteCaps(t *testing.T) {
	m := sandbox(t)
	if err := m.Configure(DSH, ConfigParams{BaseURL: "https://a/v1", APIType: "openai-completions", SK: "sk", Models: testModels}); err != nil {
		t.Fatal(err)
	}
	b, _ := osReadFile(m.DSHSettingsPath())
	if !strings.Contains(string(b), "contextWindow: 512000") || !strings.Contains(string(b), "input: [ text, image ]") {
		t.Errorf("DSH 缺少能力字段:\n%s", b)
	}
	if err := m.Configure(WB, ConfigParams{BaseURL: "https://a/v1", SK: "sk", Models: testModels}); err != nil {
		t.Fatal(err)
	}
	w, _ := osReadFile(m.WBModelsPath())
	if !strings.Contains(string(w), `"maxInputTokens": 512000`) || !strings.Contains(string(w), `"supportsImages": true`) {
		t.Errorf("WB 缺少能力字段:\n%s", w)
	}
}

// DSH 已把 settings.yaml 导入并改名为 settings.yaml.imported：体检应读改名后的文件，不能判"未配置"。
func TestCheckDSHImported(t *testing.T) {
	m := sandbox(t)
	env := map[string]string{}
	prevSet, prevGet := setEnvVar, getEnvVar
	setEnvVar = func(n, v string) error { env[n] = v; return nil }
	getEnvVar = func(n string) string { return env[n] }
	t.Cleanup(func() { setEnvVar, getEnvVar = prevSet, prevGet })
	base := "https://api.example.com/v1"
	if err := m.Configure(DSH, ConfigParams{BaseURL: base, APIType: "openai-completions", SK: "sk-1", Models: testModels}); err != nil {
		t.Fatal(err)
	}
	p := m.DSHSettingsPath()
	if err := os.Rename(p, p+".imported"); err != nil { // 模拟 DSH 导入
		t.Fatal(err)
	}
	if got := m.CheckFiles(DSH, base, "sk-1", testModels); got != CheckOK {
		t.Errorf("导入后应仍判一致，got %s", got)
	}
}
