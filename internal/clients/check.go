package clients

// 配置体检（设计文档 v0.3 §6.2）：只读本机客户端配置，比对润物AI 那一段的
// baseURL、密钥和模型列表是否与当前账号一致。不写任何文件，也不需要关闭客户端。

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"strings"
)

func isNotExist(err error) bool { return errors.Is(err, os.ErrNotExist) }

// 体检结论。
const (
	CheckOK           = "ok"           // 一致
	CheckMismatch     = "mismatch"     // 有润物AI 配置，但地址 / 密钥 / 模型不一致
	CheckMissing      = "missing"      // 没有润物AI 配置
	CheckNotInstalled = "notinstalled" // 客户端没装
	CheckUnknown      = "unknown"      // 读不出来（文件被占用等），不打扰用户
)

// CheckLabel 体检结论的中文（诊断信息用）。
func CheckLabel(s string) string {
	switch s {
	case CheckOK:
		return "一致"
	case CheckMismatch:
		return "不一致"
	case CheckMissing:
		return "未配置"
	case CheckNotInstalled:
		return "客户端未安装"
	case CheckUnknown:
		return "无法读取"
	}
	return "未检查"
}

// getEnvVar 读用户级环境变量（HKCU\Environment）。测试可替换。
var getEnvVar = func(name string) string {
	v, _ := regGetString(hkcu, `Environment`, name)
	return v
}

// Check 体检。baseURL 形如 https://host/v1；models 为 nil 时不比对模型（只比地址和密钥）。
func (m *Manager) Check(id ID, baseURL, sk string, models []string) string {
	if m.Detect(id).ExePath == "" {
		return CheckNotInstalled
	}
	return m.CheckFiles(id, baseURL, sk, models)
}

// CheckFiles 只比对配置内容，不检测安装（单测用）。
func (m *Manager) CheckFiles(id ID, baseURL, sk string, models []string) string {
	switch id {
	case WB:
		return m.checkWB(baseURL+"/chat/completions", sk, models)
	case DSH:
		return m.checkDSH(baseURL, sk, models)
	}
	return CheckUnknown
}

func (m *Manager) checkWB(chatURL, sk string, models []string) string {
	data, err := osReadFile(m.WBModelsPath())
	if err != nil {
		if isNotExist(err) {
			return CheckMissing
		}
		return CheckUnknown
	}
	var raw any
	if json.Unmarshal(data, &raw) != nil {
		return CheckMismatch // 文件损坏：重新配置会留副本再重写
	}
	var items []any
	switch v := raw.(type) {
	case []any:
		items = v
	case map[string]any:
		items, _ = v["models"].([]any)
	}
	var ids []string
	for _, it := range items {
		e, _ := it.(map[string]any)
		if e == nil || e["vendor"] != "runwu" {
			continue
		}
		if s, _ := e["url"].(string); s != chatURL {
			return CheckMismatch
		}
		if s, _ := e["apiKey"].(string); s != sk {
			return CheckMismatch
		}
		// 模型能力（上下文 / 图片）与本版写入值不同也算不一致，复购时引导更新
		if n, _ := e["maxInputTokens"].(float64); int(n) != wbMaxInputTokens {
			return CheckMismatch
		}
		if b, _ := e["supportsImages"].(bool); b != ModelImageInput {
			return CheckMismatch
		}
		id, _ := e["id"].(string)
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return CheckMissing
	}
	if models != nil && !sameList(ids, models) {
		return CheckMismatch
	}
	return CheckOK
}

// 新版 DSH 启动时会把 ~/.dsh/settings.yaml 导入到自己的 profile 配置
// （~/.dsh/profiles/<profile>/cordis.patch.yml），再把原文件改名为 settings.yaml.imported。
// 所以 settings.yaml 不在时，读 settings.yaml.imported（DSH 最近一次导入的就是它）。
func (m *Manager) checkDSH(baseURL, sk string, models []string) string {
	if m.dshUsesProfile() {
		return m.checkDSHProfile(baseURL, sk, models)
	}
	data, err := osReadFile(m.DSHSettingsPath())
	if err != nil && isNotExist(err) {
		data, err = osReadFile(m.DSHSettingsPath() + ".imported")
	}
	if err != nil {
		if isNotExist(err) {
			return CheckMissing
		}
		return CheckUnknown
	}
	gotURL, gotModels, admProvider, admModel, found, capsOK := parseDSHRunwu(splitLines(string(data)))
	if !found {
		return CheckMissing
	}
	if !capsOK { // 模型能力（上下文 / 图片）与本版写入值不同
		return CheckMismatch
	}
	if gotURL != baseURL || getEnvVar("RUNWU_API_KEY") != sk {
		return CheckMismatch
	}
	if admProvider != "runwu" {
		return CheckMismatch
	}
	if models != nil {
		if !sameList(gotModels, models) || len(models) == 0 || admModel != models[0] {
			return CheckMismatch
		}
	}
	return CheckOK
}

// parseDSHRunwu 从 settings.yaml 行里取 llm-pi-ai.providers.runwu 的 baseURL / 模型 id，
// 以及 agent-default-model 的 provider / model。
// capsOK：每个模型都带本版写入的 contextWindow 与 input。
func parseDSHRunwu(lines []string) (baseURL string, models []string, admProvider, admModel string, found, capsOK bool) {
	if i := indexOfTopKey(lines, "llm-pi-ai"); i >= 0 {
		end := blockEnd(lines, i)
		for j := i + 1; j < end; j++ {
			if !(isYAMLKeyLine(lines[j]) && strings.TrimSpace(lines[j]) == "runwu:") {
				continue
			}
			found = true
			stop := skipIndented(lines, j)
			ctxN, inN := 0, 0
			wantCtx := "contextWindow: " + strconv.Itoa(ModelContextWindow)
			for k := j + 1; k < stop && k < end; k++ {
				t := strings.TrimSpace(lines[k])
				switch {
				case strings.HasPrefix(t, "baseURL:"):
					baseURL = strings.TrimSpace(strings.TrimPrefix(t, "baseURL:"))
				case strings.HasPrefix(t, "- id:"):
					models = append(models, strings.TrimSpace(strings.TrimPrefix(t, "- id:")))
				case t == wantCtx:
					ctxN++
				case t == "input: "+dshInputValue:
					inN++
				}
			}
			capsOK = len(models) > 0 && ctxN == len(models) && inN == len(models)
			break
		}
	}
	if i := indexOfTopKey(lines, "agent-default-model"); i >= 0 {
		end := blockEnd(lines, i)
		for j := i + 1; j < end; j++ {
			t := strings.TrimSpace(lines[j])
			switch {
			case strings.HasPrefix(t, "provider:"):
				admProvider = strings.TrimSpace(strings.TrimPrefix(t, "provider:"))
			case strings.HasPrefix(t, "model:"):
				admModel = strings.TrimSpace(strings.TrimPrefix(t, "model:"))
			}
		}
	}
	return
}

func sameList(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
