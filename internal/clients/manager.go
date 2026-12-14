package clients

import "strings"

// Manager 统一分发：Detect / Configure / Restore / Launch / Configured。
// 新用户版只接线 DSH 与 WorkBuddy（ZCode 暂不提供，见 zcode_disabled.go.txt）。

// ConfigParams 写配置所需的参数。
type ConfigParams struct {
	BaseURL string   // 如 http://host:port/v1（anthropic 类不带 /v1 由调用方决定）
	APIType string   // dsh 用 openai-completions；WorkBuddy 忽略
	SK      string   // sk-xxx
	Models  []string // 默认模型排第一
}

// Detect 检测。
func (m *Manager) Detect(id ID) DetectResult {
	switch id {
	case DSH:
		return m.DetectDSH()
	case WB:
		return m.DetectWB()
	}
	return DetectResult{}
}

// StandardExePath 标准安装位置的 exe 路径（不判断安装语义，刚装完兜底用）。
func (m *Manager) StandardExePath(id ID) string {
	switch id {
	case DSH:
		return m.homeJoin("AppData", "Local", "Programs", "DeepSeek Harness", "DeepSeek Harness.exe")
	case WB:
		return m.homeJoin("AppData", "Local", "Programs", "WorkBuddy", "WorkBuddy.exe")
	}
	return ""
}

// HasStandardExe 标准安装位置是否存在可执行文件。
func (m *Manager) HasStandardExe(id ID) bool { return exeExists(m.StandardExePath(id)) }

// Configure 写入配置（调用方已处理进程检测/备份语义）。
func (m *Manager) Configure(id ID, p ConfigParams) error {
	switch id {
	case DSH:
		return m.ConfigureDSH(p.BaseURL, p.APIType, p.SK, p.Models)
	case WB:
		return m.ConfigureWB(p.BaseURL+"/chat/completions", p.SK, p.Models)
	}
	return fmtErr("未知客户端：%s", id)
}

// Restore 还原（备份覆盖回去）。返回是否有还原动作。
func (m *Manager) Restore(id ID) (bool, error) {
	switch id {
	case DSH:
		return m.RestoreDSH()
	case WB:
		return m.RestoreWB()
	}
	return false, fmtErr("未知客户端：%s", id)
}

// Launch 自动打开客户端。
func (m *Manager) Launch(id ID, d DetectResult) error {
	switch id {
	case DSH:
		return m.LaunchDSH(d)
	case WB:
		return m.LaunchWB(d)
	}
	return fmtErr("未知客户端：%s", id)
}

// Configured 判断某客户端是否已写入润物AI 配置（据其配置文件里的 runwu 锚点）。
func (m *Manager) Configured(id ID) bool {
	var path, anchor string
	switch id {
	case DSH:
		path, anchor = m.DSHSettingsPath(), "# 润物AI 自动配置"
	case WB:
		path, anchor = m.WBModelsPath(), `"runwu"`
	default:
		return false
	}
	data, err := osReadFile(path)
	if err != nil {
		return false
	}
	return strings.Contains(string(data), anchor)
}
