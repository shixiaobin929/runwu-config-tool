//go:build darwin

package clients

import (
	"os"
	"path/filepath"
)

// macOS 下的客户端检测存根实现
// 暂时返回未安装状态，实际 macOS 版本需要实现对应的检测逻辑

// LiveRunning 检查客户端活跃进程（macOS 存根）
func LiveRunning(id ID) (bool, error) {
	return false, nil
}

// ZombieRunning 检查僵尸进程（macOS 存根）
func ZombieRunning(id ID) (bool, error) {
	return false, nil
}

// VisibleRunning 检查可见窗口（macOS 存根）
func VisibleRunning(id ID) (bool, error) {
	return false, nil
}

// KillProcesses 终止进程（macOS 存根）
func KillProcesses(id ID) error {
	return nil
}

// IsInstalled 检查客户端是否已安装（macOS 存根）
func IsInstalled(id ID) bool {
	// 检查常见的 macOS 应用路径
	appName := ""
	switch id {
	case WorkBuddy:
		appName = "WorkBuddy.app"
	case DSH:
		appName = "DeepSeek Harness.app"
	default:
		return false
	}

	// 检查 /Applications 和 ~/Applications
	locations := []string{
		filepath.Join("/Applications", appName),
		filepath.Join(os.Getenv("HOME"), "Applications", appName),
	}

	for _, loc := range locations {
		if _, err := os.Stat(loc); err == nil {
			return true
		}
	}

	return false
}

// ConfigPath 返回配置文件路径（macOS）
func ConfigPath(id ID) string {
	home := os.Getenv("HOME")
	if home == "" {
		return ""
	}

	switch id {
	case WorkBuddy:
		return filepath.Join(home, ".workbuddy", "models.json")
	case DSH:
		return filepath.Join(home, ".dsh", "settings.yaml")
	default:
		return ""
	}
}

// InstallPath 返回安装路径（macOS）
func InstallPath(id ID) string {
	switch id {
	case WorkBuddy:
		return "/Applications/WorkBuddy.app"
	case DSH:
		return "/Applications/DeepSeek Harness.app"
	default:
		return ""
	}
}
