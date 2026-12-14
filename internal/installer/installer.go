// Package installer 安装包下载 + 静默安装 + 下载页兜底。
package installer

import (
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

// Progress 下载进度回调（done/total 字节；total 未知时为 0）。
type Progress func(done, total int64)

// Download 下载 url 到 dest（会被覆盖）。timeout 总时长上限。
func Download(url, dest string, timeout time.Duration, progress Progress) error {
	client := &http.Client{Timeout: 10 * time.Minute}
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	total := resp.ContentLength
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()

	// 进度节流：每 300ms 回调一次
	var done int64
	var lastEmit time.Time
	buf := make([]byte, 64*1024)
	deadline := time.Now().Add(timeout)
	for {
		if time.Now().After(deadline) {
			return fmt.Errorf("下载超时")
		}
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				return werr
			}
			done += int64(n)
			if progress != nil && time.Since(lastEmit) > 300*time.Millisecond {
				lastEmit = time.Now()
				progress(done, total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return rerr
		}
	}
	if progress != nil {
		progress(done, total)
	}
	return nil
}

// SilentInstall NSIS 静默安装（/S），等待安装进程退出，上限 10 分钟。
func SilentInstall(setupExe string) error {
	cmd := exec.Command(setupExe, "/S")
	// 安装器是控制台程序时避免在 GUI 进程下闪黑窗（NSIS 为 GUI 子系统，此标志无害）
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(10 * time.Minute):
		return fmt.Errorf("安装超时")
	}
}

// OpenURL 用系统默认浏览器打开（下载页兜底）。
func OpenURL(url string) {
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

// TempSetupPath 下载临时文件路径 %TEMP%\runwu-<name>-setup.exe。
func TempSetupPath(name string) string {
	tmp := os.TempDir()
	return filepath.Join(tmp, "runwu-"+name+"-setup.exe")
}

// FetchInstaller 下载安装包，返回可直接执行的 .exe 路径。
// 文件名沿用官方安装包的名字（取下载地址最后一段，如 dsh-latest-windows-x64.exe），
// 用户在文件夹里看到的就是官方原名；地址里取不到名字时用 <name>-setup.exe。
// 目录回退链：exe 同目录 → %LOCALAPPDATA%\润物AI\downloads → %TEMP%
// （火绒/Defender 会拦"未签名程序往 Temp 写可执行文件"，程序写自己目录通常放行）。
// 每个目录内：下载用 .part 过渡，完成后改名；同名文件被占用 / 被拒时改用「原名 (1).exe」再试一次，再不行换目录。
func FetchInstaller(url, name string, timeout time.Duration, progress Progress) (string, error) {
	var lastErr error
	official := OfficialFileName(url, name)
	stem := strings.TrimSuffix(official, filepath.Ext(official))
	for _, dir := range candidateDirs() {
		for attempt := 0; attempt < 2; attempt++ {
			if attempt > 0 {
				time.Sleep(1200 * time.Millisecond)
			}
			fn := official
			if attempt > 0 {
				fn = stem + " (1).exe"
			}
			exe := filepath.Join(dir, fn)
			part := exe + ".part"
			err := Download(url, part, timeout, progress)
			if err != nil {
				os.Remove(part)
				lastErr = err
				if strings.Contains(strings.ToLower(err.Error()), "access is denied") {
					continue // 换名再试，不行换目录
				}
				return "", err // 网络类错误直接返回
			}
			if rerr := os.Rename(part, exe); rerr != nil {
				os.Remove(part)
				lastErr = rerr
				continue
			}
			return exe, nil
		}
	}
	return "", lastErr
}

// OfficialFileName 从下载地址取官方安装包文件名（去掉 ?query、URL 解码、去掉 Windows 非法字符）。
// 不是 .exe 结尾或取不到时返回 <fallback>-setup.exe。
func OfficialFileName(rawURL, fallback string) string {
	def := fallback + "-setup.exe"
	u, err := neturl.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return def
	}
	base := path.Base(u.Path) // url.Parse 已对 Path 做过解码
	base = strings.Map(func(r rune) rune {
		if r < 32 || strings.ContainsRune(`<>:"/\\|?*`, r) {
			return -1
		}
		return r
	}, base)
	base = strings.TrimSpace(strings.TrimRight(base, ". "))
	if base == "" || base == "." || !strings.HasSuffix(strings.ToLower(base), ".exe") || len(base) > 200 {
		return def
	}
	return base
}

// candidateDirs 下载候选目录（按优先级）。
func candidateDirs() []string {
	var dirs []string
	if exe, err := os.Executable(); err == nil {
		dirs = append(dirs, filepath.Dir(exe))
	}
	if appdata := os.Getenv("LOCALAPPDATA"); appdata != "" {
		d := filepath.Join(appdata, "润物AI", "downloads")
		if os.MkdirAll(d, 0o755) == nil {
			dirs = append(dirs, d)
		}
	}
	dirs = append(dirs, os.TempDir())
	return dirs
}
