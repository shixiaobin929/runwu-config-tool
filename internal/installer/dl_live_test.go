package installer

import (
	"os"
	"testing"
	"time"
)

// 真机验证下载直链（RUNWU_LIVE=1 启用）：下载到临时目录，不安装。
func TestLiveDownloadWB(t *testing.T) {
	if os.Getenv("RUNWU_LIVE") != "1" {
		t.Skip("skip")
	}
	url := "https://download.codebuddy.cn/workbuddy/saas/win32-x64-user/WorkBuddy-win32-x64-user-5.11.3.43806934-ecace0f7.exe?src_fp=d0312523bed0640b15cd5c9008795936"
	dest := TempSetupPath("wb-test")
	defer os.Remove(dest)
	var lastPct float64
	err := Download(url, dest, 8*time.Minute, func(done, total int64) {
		if total > 0 {
			pct := float64(done) / float64(total) * 100
			if pct-lastPct > 10 {
				lastPct = pct
				t.Logf("进度 %.0f%% (%.1f/%.1f MB)", pct, float64(done)/1048576, float64(total)/1048576)
			}
		}
	})
	if err != nil {
		t.Fatalf("下载失败: %v", err)
	}
	st, _ := os.Stat(dest)
	t.Logf("下载完成: %.1f MB", float64(st.Size())/1048576)
	if st.Size() < 10*1048576 {
		t.Fatalf("文件太小，可能不是安装包: %d bytes", st.Size())
	}
}
