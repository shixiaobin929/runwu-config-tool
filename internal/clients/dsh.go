package clients

// DSH（DeepSeek Harness）：~/.dsh/settings.yaml 行级合并 + 用户级环境变量 RUNWU_API_KEY。
//
// 合并原则（v0.2.1 起，替代旧版"整块摘除 llm-pi-ai"的粗暴做法）：
//   - 只摘除本工具写入的内容：runwu provider 子块、指向 runwu 的 agent-default-model、注释行；
//     用户自己配置的其它 provider / 设置原样保留；
//   - 文件里已有顶层 llm-pi-ai 时，把 runwu 合并进它的 providers 下，不产生重复顶层 key；
//   - 已有 agent-default-model（指向非 runwu）时原地改写为 runwu——把润物AI 设为默认
//     正是本工具的职责，原内容可通过 .runwu-bak 一键还原；
//   - 写入前整体备份 .runwu-bak；UTF-8 无 BOM CRLF。

import (
	"path/filepath"
	"strconv"
	"strings"
)

// 模型能力（两个客户端共用）：上下文 512K、支持图片输入。
// DSH 的 pi-ai 模型字段为 contextWindow / input（DSH 设置页「上下文窗口」「输入类型」，十进制 K：512K = 512000）；
// WorkBuddy 对应 maxInputTokens / supportsImages。
const (
	ModelContextWindow = 512000
	ModelImageInput    = true
)

// dshInputValue DSH 模型的 input 字段值。
const dshInputValue = "[ text, image ]"

// DSHSettingsPath ~/.dsh/settings.yaml
func (m *Manager) DSHSettingsPath() string {
	return m.homeJoin(".dsh", "settings.yaml")
}

// DetectDSH 检测 DSH：DeepSeek Harness.exe 存在（注册表 DisplayIcon 或标准安装位置）= 已安装。
// 与 DetectWB 同一规则：exe 不存在一律视为未安装，残留目录/注册表不算，下次兑换自动重装。
func (m *Manager) DetectDSH() DetectResult {
	if p := findExeByRegistry("DeepSeek Harness", "DeepSeek Harness.exe"); p != "" {
		return DetectResult{Installed: true, ExePath: p}
	}
	p1 := m.homeJoin("AppData", "Local", "Programs", "DeepSeek Harness", "DeepSeek Harness.exe")
	if exeExists(p1) {
		return DetectResult{Installed: true, ExePath: p1}
	}
	return DetectResult{}
}

// dshCommentLine 润物AI 块注释（Configured() 用它做锚点，勿改文案）。
const dshCommentLine = "# 润物AI 自动配置（重复运行会更新，不会产生重复条目）"

// dshRunwuProviderLines 生成 runwu provider 子块（缩进 4，baseURL 已含 /v1）。
func dshRunwuProviderLines(baseURL, apiType string, models []string) []string {
	lines := []string{
		"    runwu:",
		"      displayName: 润物AI",
		"      apiKeyEnv: RUNWU_API_KEY",
		"      api: " + apiType,
		"      baseURL: " + baseURL,
		"      models:",
	}
	for _, id := range models {
		lines = append(lines,
			"        - id: "+id,
			"          name: "+id,
			"          contextWindow: "+strconv.Itoa(ModelContextWindow),
			"          input: "+dshInputValue)
	}
	return lines
}

// dshADMBlockLines 生成 agent-default-model 段（顶层 key）。
func dshADMBlockLines(defaultModel string) []string {
	return []string{
		"agent-default-model:",
		"  provider: runwu",
		"  model: " + defaultModel,
	}
}

// setEnvVar 环境变量写入入口（真实实现写 HKCU\Environment；测试可替换）。
var setEnvVar = setEnvVarUser

// ConfigureDSH 写入 DSH 配置。baseURL 形如 http://host:port/v1。
// 新版 DSH（有 ~/.dsh/profiles/desktop）直接改 profile patch，见 dshpatch.go。
func (m *Manager) ConfigureDSH(baseURL, apiType, sk string, models []string) error {
	if m.dshUsesProfile() {
		return m.configureDSHProfile(baseURL, apiType, sk, models)
	}
	path := m.DSHSettingsPath()
	if err := BackupFile(path); err != nil {
		return err
	}
	// 环境变量（YAML 用 apiKeyEnv 引用，不落明文 key）
	if err := setEnvVar("RUNWU_API_KEY", sk); err != nil {
		return fmtErr("写入环境变量失败：%v", err)
	}
	var kept []string
	if data, err := osReadFile(path); err == nil && len(data) > 0 {
		kept = stripRunwu(splitLines(string(data)))
	}
	out := mergeRunwuConfig(kept,
		dshRunwuProviderLines(baseURL, apiType, models), models[0])
	return WriteTextNoBOM(path, strings.Join(out, "\r\n")+"\r\n")
}

// splitLines 按行切分（容忍 CRLF/LF）。
func splitLines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(s, "\n")
}

// ---- 行级 YAML 工具 ----

// indentOf 行首缩进（空格数；tab 按 1 算，容错）。
func indentOf(line string) int {
	n := 0
	for _, r := range line {
		if r == ' ' {
			n++
		} else if r == '\t' {
			n++
		} else {
			break
		}
	}
	return n
}

// isTopLevelYAMLKey 顶层 key 行（不缩进、非空、含冒号）。
func isTopLevelYAMLKey(line string) bool {
	if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") || strings.TrimSpace(line) == "" {
		return false
	}
	i := strings.Index(line, ":")
	return i > 0
}

// topLevelYAMLKey 顶层 key 名。
func topLevelYAMLKey(line string) string {
	i := strings.Index(line, ":")
	return strings.TrimSpace(line[:i])
}

// isYAMLKeyLine 缩进级 key 行（"key:" 形式，值为空）。
func isYAMLKeyLine(line string) bool {
	t := strings.TrimSpace(line)
	if t == "" || strings.HasPrefix(t, "#") {
		return false
	}
	i := strings.Index(t, ":")
	if i < 0 {
		return false
	}
	// "key:" 后无内容才当作子块头；"key: value" 不是块头
	return strings.TrimSpace(t[i+1:]) == ""
}

// blockEnd 从 index i（顶层 key 行）找块结束（下一个顶层 key 行或文件尾）。
func blockEnd(lines []string, i int) int {
	for j := i + 1; j < len(lines); j++ {
		if isTopLevelYAMLKey(lines[j]) {
			return j
		}
	}
	return len(lines)
}

// skipIndented 跳过从 header 行开始的整个缩进块，返回块后下一行 index。
// 遇到缩进 ≤ header 的非空行即停（空行随块跳过）。
func skipIndented(lines []string, header int) int {
	h := indentOf(lines[header])
	j := header + 1
	for j < len(lines) {
		l := lines[j]
		if strings.TrimSpace(l) == "" || indentOf(l) > h {
			j++
			continue
		}
		break
	}
	return j
}

// insertLines 在 at 位置插入 lines。
func insertLines(dst []string, at int, lines []string) []string {
	out := make([]string, 0, len(dst)+len(lines))
	out = append(out, dst[:at]...)
	out = append(out, lines...)
	out = append(out, dst[at:]...)
	return out
}

// stripRunwu 摘除本工具写入过的内容，其余原样保留：
//   - dshCommentLine 注释行
//   - llm-pi-ai 块内的 runwu provider 子块（用户其它 provider 保留）
//   - 指向 runwu 的 agent-default-model 整块（指向非 runwu 的用户配置保留）
func stripRunwu(lines []string) []string {
	var out []string
	i := 0
	for i < len(lines) {
		line := lines[i]
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "# 润物AI 自动配置") {
			i++
			continue
		}
		if isTopLevelYAMLKey(line) {
			key := topLevelYAMLKey(line)
			if key == "agent-default-model" && admRefsRunwu(lines, i) {
				i = blockEnd(lines, i)
				continue
			}
			if key == "llm-pi-ai" {
				out = append(out, line)
				i++
				// 块内摘 runwu provider 子块与本工具注释行
				for i < len(lines) && !isTopLevelYAMLKey(lines[i]) {
					t := strings.TrimSpace(lines[i])
					if strings.HasPrefix(t, "# 润物AI 自动配置") {
						i++
						continue
					}
					if isYAMLKeyLine(lines[i]) && t == "runwu:" {
						i = skipIndented(lines, i)
						continue
					}
					out = append(out, lines[i])
					i++
				}
				continue
			}
		}
		out = append(out, line)
		i++
	}
	return out
}

// admRefsRunwu 判断从 index i 开始的 agent-default-model 块是否指向 runwu。
func admRefsRunwu(lines []string, i int) bool {
	end := blockEnd(lines, i)
	for j := i + 1; j < end; j++ {
		t := strings.TrimSpace(lines[j])
		if strings.HasPrefix(t, "provider:") && strings.Contains(t, "runwu") {
			return true
		}
	}
	return false
}

// mergeRunwuConfig 把润物AI 内容合并进保留行：
//   - 已有顶层 llm-pi-ai → runwu provider 插进它的 providers 下（不产生重复顶层 key），
//     并在该 key 前补注释行（Configured 锚点）；否则在文件末尾追加完整块
//   - 已有顶层 agent-default-model（strip 后只剩用户指向非 runwu 的）→ 原地改写指向 runwu；
//     否则追加
func mergeRunwuConfig(kept []string, providerLines []string, defaultModel string) []string {
	out := append([]string{}, kept...)
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}

	llmIdx := indexOfTopKey(out, "llm-pi-ai")
	if llmIdx >= 0 {
		end := blockEnd(out, llmIdx)
		provIdx := -1
		for i := llmIdx + 1; i < end; i++ {
			if isYAMLKeyLine(out[i]) && strings.HasPrefix(strings.TrimSpace(out[i]), "providers:") {
				provIdx = i
				break
			}
		}
		if provIdx >= 0 {
			out = insertLines(out, provIdx+1, providerLines)
		} else {
			out = insertLines(out, llmIdx+1, append([]string{"  providers:"}, providerLines...))
		}
		out = insertLines(out, llmIdx, []string{dshCommentLine})
	} else {
		if len(out) > 0 {
			out = append(out, "")
		}
		out = append(out, dshCommentLine, "llm-pi-ai:", "  providers:")
		out = append(out, providerLines...)
	}

	if admIdx := indexOfTopKey(out, "agent-default-model"); admIdx >= 0 {
		out = rewriteADM(out, admIdx, defaultModel)
	} else {
		out = append(out, "", dshCommentLine)
		out = append(out, dshADMBlockLines(defaultModel)...)
	}
	return out
}

// indexOfTopKey 找第一个名为 key 的顶层 key 行 index；没有返回 -1。
func indexOfTopKey(lines []string, key string) int {
	for i, l := range lines {
		if isTopLevelYAMLKey(l) && topLevelYAMLKey(l) == key {
			return i
		}
	}
	return -1
}

// rewriteADM 把已有的 agent-default-model 块原地改写为指向 runwu + 默认模型。
func rewriteADM(out []string, admIdx int, defaultModel string) []string {
	end := blockEnd(out, admIdx)
	provDone, modelDone := false, false
	for i := admIdx + 1; i < end; i++ {
		t := strings.TrimSpace(out[i])
		switch {
		case strings.HasPrefix(t, "provider:"):
			out[i] = strings.Repeat(" ", indentOf(out[i])) + "provider: runwu"
			provDone = true
		case strings.HasPrefix(t, "model:"):
			out[i] = strings.Repeat(" ", indentOf(out[i])) + "model: " + defaultModel
			modelDone = true
		}
	}
	if !provDone || !modelDone {
		var add []string
		if !provDone {
			add = append(add, "  provider: runwu")
		}
		if !modelDone {
			add = append(add, "  model: "+defaultModel)
		}
		out = insertLines(out, end, add)
	}
	return out
}

// RestoreDSH 还原 DSH 配置（settings.yaml + 环境变量不动）。
func (m *Manager) RestoreDSH() (bool, error) {
	if m.dshUsesProfile() {
		return RestoreFile(m.DSHProfilePatchPath())
	}
	return RestoreFile(m.DSHSettingsPath())
}

// LaunchDSH 启动 DSH。
func (m *Manager) LaunchDSH(d DetectResult) error {
	exe := d.ExePath
	if !exeExists(exe) {
		exe = m.homeJoin("AppData", "Local", "Programs", "DeepSeek Harness", "DeepSeek Harness.exe")
	}
	if !exeExists(exe) {
		return fmtErr("未找到 DSH 可执行文件，无法自动打开")
	}
	return startProcess(exe, filepath.Dir(exe))
}
