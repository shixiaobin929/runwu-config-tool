package clients

// WorkBuddy：~/.workbuddy/models.json 追加 {id, vendor:"runwu", url, apiKey, models 属性} 条目。
// 兼容两种文件形态：JSON 数组、或含 "models" 数组的对象。过滤 vendor==runwu 后追加，幂等。

import (
	"encoding/json"
	"fmt"
)

// WBModelsPath ~/.workbuddy/models.json
func (m *Manager) WBModelsPath() string { return m.homeJoin(".workbuddy", "models.json") }

// DetectWB 检测：WorkBuddy.exe 存在（注册表 DisplayIcon 或标准安装位置）= 已安装。
// exe 不存在时一律视为未安装（即使注册表/配置目录残留）——下次兑换会自动重新下载覆盖，
// 这比"残留也算已装但点开失败"更符合用户预期。
func (m *Manager) DetectWB() DetectResult {
	if p := findExeByRegistry("WorkBuddy", "WorkBuddy.exe"); p != "" {
		return DetectResult{Installed: true, ExePath: p}
	}
	p2 := m.homeJoin("AppData", "Local", "Programs", "WorkBuddy", "WorkBuddy.exe")
	if exeExists(p2) {
		return DetectResult{Installed: true, ExePath: p2}
	}
	return DetectResult{}
}

// wbMaxInputTokens 写入条目的最大输入 token 上限（= 上下文 512K，见 ModelContextWindow）。
const wbMaxInputTokens = ModelContextWindow

// wbEntry 单个模型条目。
type wbEntry struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Vendor            string `json:"vendor"`
	APIKey            string `json:"apiKey"`
	URL               string `json:"url"`
	MaxInputTokens    int    `json:"maxInputTokens"`
	SupportsToolCall  bool   `json:"supportsToolCall"`
	SupportsImages    bool   `json:"supportsImages"`
	SupportsReasoning bool   `json:"supportsReasoning"`
}

// wbEntries 生成新条目。
func wbEntries(sk, chatURL string, models []string) []wbEntry {
	out := make([]wbEntry, 0, len(models))
	for _, id := range models {
		out = append(out, wbEntry{
			ID:               id,
			Name:             id,
			Vendor:           "runwu",
			APIKey:           sk,
			URL:              chatURL,
			MaxInputTokens:   wbMaxInputTokens,
			SupportsToolCall: true,
			SupportsImages:   ModelImageInput,
		})
	}
	return out
}

// ConfigureWB 写入。chatURL 形如 http://host:port/v1/chat/completions。
func (m *Manager) ConfigureWB(chatURL, sk string, models []string) error {
	path := m.WBModelsPath()
	if err := BackupFile(path); err != nil {
		return err
	}
	fresh := wbEntries(sk, chatURL, models)

	data, err := osReadFile(path)
	if err != nil || len(data) == 0 {
		// 不存在或空 → 直接写数组
		b, _ := json.MarshalIndent(fresh, "", "  ")
		return WriteTextNoBOM(path, string(b)+"\n")
	}
	var raw any
	if jsonErr := json.Unmarshal(data, &raw); jsonErr != nil {
		// 解析失败：先把损坏的原件留一份副本（不无声丢失用户内容），再写新数组。
		// 副本后缀 .runwu-invalid，用户可手工比对找回。
		_ = osWriteFile(path+".runwu-invalid", data, 0o644)
		b, _ := json.MarshalIndent(fresh, "", "  ")
		return WriteTextNoBOM(path, string(b)+"\n")
	}

	switch v := raw.(type) {
	case []any:
		kept := filterRunwu(v)
		all := append(kept, toAny(fresh)...)
		b, _ := json.MarshalIndent(all, "", "  ")
		return WriteTextNoBOM(path, string(b)+"\n")
	case map[string]any:
		doc := v
		existing, _ := doc["models"].([]any)
		doc["models"] = append(filterRunwu(existing), toAny(fresh)...)
		b, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return err
		}
		return WriteTextNoBOM(path, string(b)+"\n")
	default:
		b, _ := json.MarshalIndent(fresh, "", "  ")
		return WriteTextNoBOM(path, string(b)+"\n")
	}
}

// filterRunwu 过滤掉 vendor==runwu 的旧条目。
func filterRunwu(items []any) []any {
	var kept []any
	for _, it := range items {
		m, _ := it.(map[string]any)
		if m != nil && m["vendor"] == "runwu" {
			continue
		}
		kept = append(kept, it)
	}
	return kept
}

func toAny(entries []wbEntry) []any {
	out := make([]any, 0, len(entries))
	for _, e := range entries {
		out = append(out, e)
	}
	return out
}

// RestoreWB 还原。
func (m *Manager) RestoreWB() (bool, error) {
	return RestoreFile(m.WBModelsPath())
}

// LaunchWB 启动。
func (m *Manager) LaunchWB(d DetectResult) error {
	exe := d.ExePath
	if !exeExists(exe) {
		exe = findExeByRegistry("WorkBuddy", "WorkBuddy.exe")
	}
	if !exeExists(exe) {
		exe = m.homeJoin("AppData", "Local", "Programs", "WorkBuddy", "WorkBuddy.exe")
	}
	if !exeExists(exe) {
		return fmt.Errorf("未找到 WorkBuddy 可执行文件，无法自动打开")
	}
	return startProcess(exe, "")
}
