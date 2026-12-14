package clients

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func sandbox(t *testing.T) *Manager {
	t.Helper()
	// 沙盒测试不写真实用户环境变量
	prev := setEnvVar
	setEnvVar = func(name, value string) error { return nil }
	t.Cleanup(func() { setEnvVar = prev })
	return &Manager{Home: t.TempDir()}
}

var testModels = []string{"deepseek-v4.1-flash-1017", "glm-5.3-flash"}

// ---- DSH ----

func TestDSHWriteAndIdempotent(t *testing.T) {
	m := sandbox(t)
	path := m.DSHSettingsPath()

	// 预置用户自己的配置
	userCfg := "my-provider:\r\n  apiKey: keep-me\r\nother:\r\n  v: 2\r\n"
	if err := WriteTextNoBOM(path, userCfg); err != nil {
		t.Fatal(err)
	}
	p := ConfigParams{BaseURL: "http://x:3000/v1", APIType: "openai-completions", SK: "sk-t", Models: testModels}
	if err := m.Configure(DSH, p); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	data, _ := os.ReadFile(path)
	s := string(data)
	if !strings.Contains(s, "runwu:") || !strings.Contains(s, "my-provider:") || !strings.Contains(s, "keep-me") {
		t.Fatalf("写入后缺少内容：\n%s", s)
	}
	if !strings.Contains(s, "model: deepseek-v4.1-flash-1017") {
		t.Fatalf("默认模型未排第一：\n%s", s)
	}
	if HasBackup(path) {
		t.Log("备份已生成（符合预期）")
	}

	// 重跑：幂等，用户内容保留，无重复块
	data, _ = os.ReadFile(path)
	beforeSecond := string(data) // 第二次写入前的状态（还原应回到这里）
	if err := m.Configure(DSH, p); err != nil {
		t.Fatalf("Re-Configure: %v", err)
	}
	data, _ = os.ReadFile(path)
	s = string(data)
	if strings.Count(s, "runwu:") != 1 {
		t.Fatalf("重跑产生重复块（runwu 出现 %d 次）：\n%s", strings.Count(s, "runwu:"), s)
	}
	if !strings.Contains(s, "keep-me") {
		t.Fatal("重跑丢了用户内容")
	}
	if !m.Configured(DSH) {
		t.Fatal("Configured(DSH) 应为 true")
	}

	// 还原：应回到第二次写入前（= 第一次写入结果）的状态
	if ok, err := m.Restore(DSH); err != nil || !ok {
		t.Fatalf("Restore: ok=%v err=%v", ok, err)
	}
	data, _ = os.ReadFile(path)
	if string(data) != beforeSecond {
		t.Fatalf("还原后内容不符（应回到第二次写入前的状态）：\n%s", string(data))
	}
}

// TestDSHMergeIntoExistingLLM 用户已有 llm-pi-ai（含自己的 provider）时：
// runwu 合并进 providers 下、不产生重复顶层 key、用户 provider 保留、
// agent-default-model 原地改写为 runwu，且从第二遍起输出逐字节稳定。
func TestDSHMergeIntoExistingLLM(t *testing.T) {
	m := sandbox(t)
	path := m.DSHSettingsPath()
	userCfg := "llm-pi-ai:\r\n" +
		"  timeout: 30\r\n" +
		"  providers:\r\n" +
		"    openai:\r\n" +
		"      displayName: openai\r\n" +
		"      apiKey: sk-user\r\n" +
		"      models:\r\n" +
		"        - id: gpt-x\r\n" +
		"agent-default-model:\r\n" +
		"  provider: openai\r\n" +
		"  model: gpt-x\r\n"
	if err := WriteTextNoBOM(path, userCfg); err != nil {
		t.Fatal(err)
	}
	if err := m.ConfigureDSH("http://x:3000/v1", "openai-completions", "sk-t", testModels); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(path)
	s1 := string(data)
	if strings.Count(s1, "llm-pi-ai:") != 1 {
		t.Fatalf("llm-pi-ai 顶层 key 应只有 1 个：\n%s", s1)
	}
	if !strings.Contains(s1, "sk-user") || !strings.Contains(s1, "openai:") {
		t.Fatalf("用户自己的 provider 被删了：\n%s", s1)
	}
	if strings.Count(s1, "agent-default-model:") != 1 {
		t.Fatalf("agent-default-model 顶层 key 应只有 1 个：\n%s", s1)
	}
	if !strings.Contains(s1, "  provider: runwu") || !strings.Contains(s1, "  model: deepseek-v4.1-flash-1017") {
		t.Fatalf("agent-default-model 未原地改写为 runwu：\n%s", s1)
	}

	// 第二遍、第三遍输出一致（幂等收敛）
	for i := 2; i <= 3; i++ {
		if err := m.ConfigureDSH("http://x:3000/v1", "openai-completions", "sk-t", testModels); err != nil {
			t.Fatal(err)
		}
	}
	data, _ = os.ReadFile(path)
	s2 := string(data)
	if strings.Count(s2, "runwu:") != 1 || strings.Count(s2, "sk-user") != 1 {
		t.Fatalf("多次运行后内容异常：\n%s", s2)
	}
	if err := m.ConfigureDSH("http://x:3000/v1", "openai-completions", "sk-t", testModels); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(path)
	if string(data) != s2 {
		t.Fatalf("输出未收敛（第 3/4 遍不同）：\n--- 第3遍 ---\n%s\n--- 第4遍 ---\n%s", s2, string(data))
	}
}

// TestDSHStripKeepsNonRunwuADM 用户自己的 agent-default-model（指向非 runwu）不应被摘除。
func TestDSHStripKeepsNonRunwuADM(t *testing.T) {
	src := "agent-default-model:\r\n  provider: openai\r\n  model: gpt-x\r\n"
	want := splitLines(src)
	got := stripRunwu(want)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("用户的 agent-default-model 被误删：got %#v want %#v", got, want)
	}
}

// TestWBBrokenJSONKeepsCopy WorkBuddy 配置文件损坏时：先留 .runwu-invalid 副本再写新数组。
func TestWBBrokenJSONKeepsCopy(t *testing.T) {
	m := sandbox(t)
	path := m.WBModelsPath()
	if err := WriteTextNoBOM(path, "{broken json!!"); err != nil {
		t.Fatal(err)
	}
	p := ConfigParams{BaseURL: "http://x:3000/v1/chat/completions", SK: "sk-t", Models: testModels}
	if err := m.Configure(WB, p); err != nil {
		t.Fatalf("Configure: %v", err)
	}
	b, err := os.ReadFile(path + ".runwu-invalid")
	if err != nil {
		t.Fatalf("损坏原件副本未保留：%v", err)
	}
	if string(b) != "{broken json!!" {
		t.Fatalf("副本内容不符：%q", string(b))
	}
	data, _ := os.ReadFile(path)
	var arr []map[string]any
	if json.Unmarshal(data, &arr) != nil || len(arr) == 0 || arr[0]["vendor"] != "runwu" {
		t.Fatalf("重写后的文件应为含 runwu 条目的 JSON 数组：%s", string(data))
	}
}
