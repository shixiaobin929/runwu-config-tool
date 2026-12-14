// Package clients 实现 DSH / WorkBuddy 两个客户端的
// 已安装检测、配置写入（只增不改 + .runwu-bak 备份）、还原、启动。
package clients

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"golang.org/x/sys/windows"
)

// ID 客户端标识。
type ID string

const (
	DSH ID = "dsh"
	// ZCode 保留常量以便未来扩展，但本版不支持（见 Valid / version.Supported）。
	ZCode ID = "zcode"
	WB    ID = "wb"
)

// Valid 是否为支持的客户端（新用户版：ZCode 暂不提供）。
func Valid(id string) bool { return ID(id) == DSH || ID(id) == WB }

// Short 客户端短名（用于窗口标题、按钮文案；全名太长）。
func Short(id ID) string {
	switch id {
	case DSH:
		return "DSH"
	case WB:
		return "WorkBuddy"
	}
	return string(id)
}

// Name 客户端显示名。
func Name(id ID) string {
	switch id {
	case DSH:
		return "DeepSeek Harness"
	case WB:
		return "WorkBuddy"
	}
	return string(id)
}

// DetectResult 检测结果。
type DetectResult struct {
	Installed bool
	ExePath   string // 真实 exe；可能为空
}

// Manager 客户端操作集合。Home 可覆盖用户主目录（沙盒测试用）。
type Manager struct {
	Home string
}

// NewManager 默认用真实用户主目录。
// 用户主目录依次尝试：KnownFolderPath(FOLDERID_Profile)（Windows API，不依赖环境变量）
// → os.UserHomeDir → USERPROFILE → HOMEDRIVE+HOMEPATH。
// 个别启动上下文环境变量不完整，仅靠 env 会导致客户端状态误报"未安装"。
func NewManager() (*Manager, error) {
	// 首选：Known Folder API（服务级解析，不受启动环境影响）
	if p, kerr := windows.KnownFolderPath(windows.FOLDERID_Profile, windows.KF_FLAG_DEFAULT); kerr == nil && strings.TrimSpace(p) != "" {
		return &Manager{Home: p}, nil
	}
	h, err := os.UserHomeDir()
	if err != nil || strings.TrimSpace(h) == "" {
		h = os.Getenv("USERPROFILE")
	}
	if strings.TrimSpace(h) == "" {
		if hd, hp := os.Getenv("HOMEDRIVE"), os.Getenv("HOMEPATH"); hd != "" && hp != "" {
			h = hd + hp
		}
	}
	if strings.TrimSpace(h) == "" {
		return nil, fmt.Errorf("无法解析用户主目录（Known Folder 与环境变量均不可用）")
	}
	return &Manager{Home: h}, nil
}

func (m *Manager) homeJoin(parts ...string) string {
	return filepath.Join(append([]string{m.Home}, parts...)...)
}

// homeStat 主目录下相对路径的 Stat。
func (m *Manager) homeStat(parts ...string) (os.FileInfo, error) {
	return os.Stat(m.homeJoin(parts...))
}

// osReadFile os.ReadFile 别名（保持各文件调用一致）。
func osReadFile(path string) ([]byte, error) { return os.ReadFile(path) }

// osWriteFile os.WriteFile 别名（保持各文件调用一致）。
func osWriteFile(path string, data []byte, perm os.FileMode) error {
	return os.WriteFile(path, data, perm)
}

// osStat os.Stat 别名。
func osStat(path string) (os.FileInfo, error) { return os.Stat(path) }

// startProcess 分离启动 exe（GUI 程序，不等待）。
func startProcess(exe, dir string) error {
	return execStart(exe, dir)
}

// BackupFile 目标存在则复制为 <path>.runwu-bak（覆盖旧备份）。
func BackupFile(path string) error {
	bak := path + ".runwu-bak"
	if _, err := os.Stat(path); err != nil {
		return nil // 目标不存在，无需备份
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return os.WriteFile(bak, data, 0o644)
}

// RestoreFile 用 <path>.runwu-bak 覆盖回去；无备份返回 false。
func RestoreFile(path string) (bool, error) {
	bak := path + ".runwu-bak"
	if _, err := os.Stat(bak); err != nil {
		return false, nil
	}
	data, err := os.ReadFile(bak)
	if err != nil {
		return false, err
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return false, err
	}
	return true, nil
}

// HasBackup 是否存在备份。
func HasBackup(path string) bool {
	_, err := os.Stat(path + ".runwu-bak")
	return err == nil
}

// WriteTextNoBOM UTF-8 无 BOM 写入（CRLF 内容由调用方拼好）。
func WriteTextNoBOM(path string, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(content), 0o644)
}

// ---- 已安装检测：固定路径 + 注册表 ----

// exeExists 文件存在且是 exe。
func exeExists(path string) bool {
	if filepath.Ext(path) != ".exe" {
		return false
	}
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}

// findExeByRegistry 对齐 PS Find-ExeByRegistry：
// 遍历三根卸载表，DisplayName 包含 match →
// 先试 DisplayIcon（去引号/去参数、.exe、存在、文件名非 Uninstall 开头），
// 再试 InstallLocation + exeName。
func findExeByRegistry(match, exeName string) string {
	roots := []string{
		`Software\Microsoft\Windows\CurrentVersion\Uninstall`,
		`Software\Wow6432Node\Microsoft\Windows\CurrentVersion\Uninstall`,
	}
	for _, root := range roots {
		for _, hive := range []registryHive{hkcu, hklm} {
			keys, err := regSubKeys(hive, root)
			if err != nil {
				continue
			}
			for _, k := range keys {
				display, _ := regGetString(hive, root+`\`+k, "DisplayName")
				if !strings.Contains(display, match) {
					continue
				}
				icon, _ := regGetString(hive, root+`\`+k, "DisplayIcon")
				if p := cleanDisplayIcon(icon); p != "" && exeExists(p) {
					base := filepath.Base(p)
					if !strings.HasPrefix(strings.ToLower(base), "uninstall") {
						return p
					}
				}
				loc, _ := regGetString(hive, root+`\`+k, "InstallLocation")
				loc = strings.TrimRight(strings.TrimSpace(loc), `\`)
				if loc != "" && exeExists(filepath.Join(loc, exeName)) {
					return filepath.Join(loc, exeName)
				}
			}
		}
	}
	return ""
}

// cleanDisplayIcon 清洗 DisplayIcon：按逗号切第一段、去引号、须以 .exe 结尾。
func cleanDisplayIcon(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if i := strings.Index(s, ","); i >= 0 {
		s = s[:i]
	}
	s = strings.Trim(strings.TrimSpace(s), `"`)
	if !strings.HasSuffix(strings.ToLower(s), ".exe") {
		return ""
	}
	return s
}

// hasUninstallEntry 卸载表里是否存在 DisplayName 含 match 的条目。
// 用途：区分"已注册的安装"与"卸载残留"——用户卸载后目录可能没删净，
// 残留 exe 不能当作已安装（启动即失败），应走重新下载安装。
func hasUninstallEntry(match string) bool {
	roots := []string{
		`Software\Microsoft\Windows\CurrentVersion\Uninstall`,
		`Software\Wow6432Node\Microsoft\Windows\CurrentVersion\Uninstall`,
	}
	for _, root := range roots {
		for _, hive := range []registryHive{hkcu, hklm} {
			keys, err := regSubKeys(hive, root)
			if err != nil {
				continue
			}
			for _, k := range keys {
				if display, _ := regGetString(hive, root+`\`+k, "DisplayName"); strings.Contains(display, match) {
					return true
				}
			}
		}
	}
	return false
}

// ---- 本工具安装标记 ----
// 安装成功后写一个标记文件；此后即使 NSIS 没写注册表项，也不会被当成残留反复重装。

func markerPath(id ID) string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		return ""
	}
	return filepath.Join(base, "润物AI", "installed-"+string(id)+".json")
}

// installMarker 标记内容。
type installMarker struct {
	InstalledAt string `json:"installedAt"`
	Exe         string `json:"exe"`
}

// SaveInstallMarker 记录"本工具成功安装过该客户端"。
func SaveInstallMarker(id ID, exePath string) error {
	p := markerPath(id)
	if p == "" {
		return nil
	}
	b, err := json.Marshal(installMarker{
		InstalledAt: time.Now().Format("2006-01-02 15:04:05"),
		Exe:         exePath,
	})
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, b, 0o644)
}

// InstallMarkerExists 是否存在本工具的安装标记。
func InstallMarkerExists(id ID) bool {
	p := markerPath(id)
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

// IsRunning 检测进程名列表（不带 .exe 后缀）是否有任一在跑。
func IsRunning(names ...string) bool {
	for _, n := range names {
		if tasklistHas(n) {
			return true
		}
	}
	return false
}

// ProcessNames 各客户端的进程名。
func ProcessNames(id ID) []string {
	switch id {
	case DSH:
		return []string{"DeepSeek Harness", "DSH NEXT", "DSH Desktop", "dsh"}
	case WB:
		// WorkBuddy 实际进程名为 "WorkBuddy-app"（Electron 风格），本体的 "WorkBuddy" 一并保留
		return []string{"WorkBuddy", "WorkBuddy-app"}
	}
	return nil
}

// 下载地址未配置时的兜底提示（remoteconfig 找不到条目时用）。
const MissingInstallURL = "该客户端的下载地址还没配置，请联系客服获取安装包"

// fmtErr 便捷错误。
func fmtErr(format string, a ...any) error { return fmt.Errorf(format, a...) }
