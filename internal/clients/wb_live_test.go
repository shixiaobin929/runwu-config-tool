package clients

// 真机端到端验证（RUNWU_LIVE=1 启用）：
//   残留检测（应判未安装）→ 远程配置取直链 → 下载 → 静默安装 →
//   检测（应判已安装）→ 启动 → 进程存活。
// 这条链路正是 GUI「一键兑换配置」第 6 步做的事。
//
// 用法：RUNWU_LIVE=1 go test ./internal/clients/ -run TestLiveWBChain -v -timeout 30m

import (
	"os"
	"testing"
	"time"

	"runwu-newbie-gui/internal/api"
	"runwu-newbie-gui/internal/installer"
	"runwu-newbie-gui/internal/remoteconfig"
)

func TestLiveWBChain(t *testing.T) {
	if os.Getenv("RUNWU_LIVE") != "1" {
		t.Skip("skip: 需 RUNWU_LIVE=1")
	}
	m, err := NewManager()
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	// ---- 1. 残留目录不应被当成已安装 ----
	det := m.Detect(WB)
	if det.ExePath != "" {
		t.Fatalf(`前置条件失败：检测到 ExePath=%s。
本用例假定当前机器 WorkBuddy 处于"已卸载+目录残留"状态；若已重新安装，请先卸载或删除
%s 后再跑。`, det.ExePath, m.StandardExePath(WB))
	}
	t.Logf("✓ 残留目录正确判定为未安装")

	// ---- 2. 从远程配置拿安装包直链（与 GUI 流程一致）----
	ac := api.New(api.DefaultServer)
	cfg, err := remoteconfig.Fetch(ac)
	if err != nil {
		t.Fatalf("拉取远程配置: %v", err)
	}
	url := cfg.InstallURLs["wb"]
	if url == "" {
		t.Fatalf("远程配置里没有 WorkBuddy 安装包直链（后台 api_info 需配置「WorkBuddy安装包」）")
	}
	t.Logf("✓ 安装包直链: %s", url)

	// ---- 3. 下载（GUI 同款 FetchInstaller）----
	dest, err := installer.FetchInstaller(url, "wb", 15*time.Minute, func(done, total int64) {
		if total > 0 {
			pct := float64(done) / float64(total) * 100
			if pct/10 != pctLast/10 {
				pctLast = pct
				t.Logf("下载 %.0f%% (%.0f MB)", pct, float64(done)/1048576)
			}
		}
	})
	if err != nil {
		t.Fatalf("下载失败: %v", err)
	}
	t.Logf("✓ 下载完成: %s", dest)

	// ---- 4. 静默安装（GUI 同款 /S）----
	t.Logf("开始静默安装（上限 10 分钟）…")
	if err := installer.SilentInstall(dest); err != nil {
		t.Fatalf("静默安装失败: %v", err)
	}
	time.Sleep(2 * time.Second)

	// ---- 5. 安装后检测（模拟 flow 的兜底逻辑）----
	det = m.Detect(WB)
	if det.ExePath == "" && m.HasStandardExe(WB) {
		det = DetectResult{Installed: true, ExePath: m.StandardExePath(WB)}
	}
	if det.ExePath == "" {
		t.Fatalf("安装后仍未检测到 exe（标准路径 %s）", m.StandardExePath(WB))
	}
	t.Logf("✓ 安装后检测到: %s", det.ExePath)

	// 注册表卸载项是否出现（决定以后会不会被误判为残留）
	if hasUninstallEntry("WorkBuddy") {
		t.Logf("✓ 安装器写入了注册表卸载项（此后不会再误判残留）")
	} else {
		t.Logf("⚠ 安装器没写注册表卸载项——依赖本工具安装标记防误判")
	}

	// ---- 6. 写标记（flow 同款）----
	if err := SaveInstallMarker(WB, det.ExePath); err != nil {
		t.Logf("写安装标记失败（不影响本次）: %v", err)
	}

	// ---- 7. 启动并确认存活（这是上次"打不开"的环节）----
	if err := m.Launch(WB, det); err != nil {
		t.Fatalf("启动失败: %v", err)
	}
	time.Sleep(8 * time.Second)
	if !IsRunning(ProcessNames(WB)...) {
		t.Fatalf("✗ 启动后 8 秒进程未存活——新装的 WorkBuddy 在本机也无法运行")
	}
	t.Logf("✓✓ WorkBuddy 已启动且进程存活——残留问题的修复链路全部打通")

	// 留着进程给用户直接用，不清理
}

var pctLast float64
