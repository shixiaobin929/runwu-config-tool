package main

// 联系客服弹窗（二维码 + 话术）、诊断信息、配置体检、打开外部链接（设计文档 v0.3 §5.3 / §6.4）。

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/wailsapp/go-webview2/webviewloader"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"

	"runwu-newbie-gui/internal/clients"
	"runwu-newbie-gui/internal/remoteconfig"
	"runwu-newbie-gui/internal/state"
	"runwu-newbie-gui/internal/version"
)

// SupportInfo 联系客服弹窗内容。
type SupportInfo struct {
	QR   string `json:"qr"`   // 二维码图片 data URL；空 = 没有图片，只显示话术
	Text string `json:"text"` // 客服话术（远程常见问答"客服"条目，取不到用内置默认）
}

// qrMaxBytes 二维码图片大小上限（防止后台误填成大文件把内存撑爆）。
const qrMaxBytes = 3 << 20

// GetSupport 取客服二维码与话术。二维码地址走远程配置「客服二维码」条目，
// 下载成功就缓存到本机；下载失败或断网时用上次缓存。后台删掉条目（在线且没配）则不显示图片。
func (a *App) GetSupport() SupportInfo {
	a.waitConnect(4 * time.Second)
	a.mu.Lock()
	cfg := a.rcfg
	a.mu.Unlock()

	out := SupportInfo{Text: remoteconfig.DefaultSupport}
	online := cfg != nil
	url := ""
	if online {
		if cfg.Support != "" {
			out.Text = cfg.Support
		}
		url = cfg.SupportQR
	}
	if online && url == "" {
		return out
	}
	if url != "" {
		if data, err := fetchImage(url, 8*time.Second); err == nil {
			_ = saveQRCache(data)
			out.QR = dataURL(data)
			return out
		} else {
			a.writeLog("下载客服二维码失败：" + err.Error())
		}
	}
	if data, err := os.ReadFile(qrCachePath()); err == nil && isImage(data) {
		out.QR = dataURL(data)
	}
	return out
}

func qrCachePath() string {
	return filepath.Join(os.Getenv("APPDATA"), "润物AI", "cache", "support-qr.img")
}

func saveQRCache(data []byte) error {
	p := qrCachePath()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, p)
}

// fetchImage 下载图片；非 2xx、超限、不是图片都算失败。
func fetchImage(url string, timeout time.Duration) ([]byte, error) {
	if !isHTTPURL(url) {
		return nil, fmt.Errorf("地址不是 http(s)：%s", url)
	}
	c := &http.Client{Timeout: timeout}
	resp, err := c.Get(url)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, qrMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > qrMaxBytes {
		return nil, fmt.Errorf("图片超过 %d MB", qrMaxBytes>>20)
	}
	if !isImage(data) {
		return nil, fmt.Errorf("内容不是图片（%s）", http.DetectContentType(data))
	}
	return data, nil
}

func isImage(data []byte) bool {
	return len(data) > 0 && strings.HasPrefix(http.DetectContentType(data), "image/")
}

func dataURL(data []byte) string {
	return "data:" + http.DetectContentType(data) + ";base64," + base64.StdEncoding.EncodeToString(data)
}

func isHTTPURL(u string) bool {
	l := strings.ToLower(strings.TrimSpace(u))
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://")
}

// OpenURL 用系统浏览器打开外部链接（出错面板的「打开下载地址」等）。只放行 http(s)。
func (a *App) OpenURL(u string) string {
	if !isHTTPURL(u) {
		return "链接格式不对"
	}
	openBrowser(strings.TrimSpace(u))
	return ""
}

// CheckConfig 本地只读配置体检（不联网）：用本机保存的密钥和当前服务器地址比对客户端配置，不比对模型。
// 复购流程里的体检会额外比对模型列表，见 flow.finishRedeemOnly。
func (a *App) CheckConfig() string {
	if !a.lc.OK || !a.ensureMgr() {
		return clients.CheckUnknown
	}
	phone := state.NormalizePhone(state.LoadCurrent())
	sk := ""
	if s := state.Load(phone); phone != "" && s != nil {
		sk = s.SK
	}
	if sk == "" {
		if a.mgr.Detect(a.clientID).ExePath == "" {
			return clients.CheckNotInstalled
		}
		return clients.CheckMissing
	}
	return a.mgr.Check(a.clientID, a.currentAPI().Server+"/v1", sk, nil)
}

// CopyDiagnostics 生成诊断信息并复制到剪贴板。手机号打码，不含密码和完整密钥。返回空串成功。
func (a *App) CopyDiagnostics() string {
	text := a.Diagnostics()
	if err := runtime.ClipboardSetText(a.ctx, text); err != nil {
		return "复制失败：" + err.Error()
	}
	return ""
}

// Diagnostics 诊断信息纯文本。
func (a *App) Diagnostics() string {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	line("润物AI 配置工具诊断信息")
	line("时间：%s", time.Now().Format("2006-01-02 15:04:05"))
	if a.lc.OK {
		line("版本：%s · 客户端：%s（来源：配置文件）", version.AppVersion, clients.Name(a.clientID))
	} else {
		line("版本：%s · 客户端：未确定（配置文件读取失败：%s %s）", version.AppVersion, a.lc.Reason, a.lc.Detail)
	}
	line("程序目录：%s · 压缩包内运行：%s", a.lc.ExeDir, yesNo(a.lc.InArchive))

	a.mu.Lock()
	srv, src, failed, lastErr := "", a.serverSrc, a.connectFailed, a.lastErr
	if a.api != nil {
		srv = a.api.Server
	}
	a.mu.Unlock()
	conn := "正常"
	if failed {
		conn = "失败"
	}
	select {
	case <-a.connectDone:
	default:
		conn = "连接中"
	}
	if src == "" {
		src = "未连通"
	}
	line("服务器：%s（来源：%s）· 连接：%s", srv, src, conn)

	phone := state.NormalizePhone(state.LoadCurrent())
	if phone != "" {
		s := state.Load(phone)
		cred, key := "无", "无"
		if s != nil && s.Password != "" {
			cred = "有"
		}
		if s != nil && s.SK != "" {
			key = maskKey(s.SK)
		}
		line("账号：%s · 本机凭据：%s · 密钥：%s", state.Mask(phone), cred, key)
	} else {
		line("账号：本机没有保存账号")
	}

	if a.lc.OK && a.ensureMgr() {
		det := a.mgr.Detect(a.clientID)
		inst := "未安装"
		if det.ExePath != "" {
			inst = "已安装 " + det.ExePath
		}
		running := clients.LiveRunning(clients.ProcessNames(a.clientID)...)
		line("客户端：%s · 运行中：%s · 配置体检：%s", inst, yesNo(running), clients.CheckLabel(a.CheckConfig()))
	}

	line("系统：%s · WebView2：%s", windowsVersion(), webview2Version())
	if lastErr != nil {
		credited := "未到账/未兑换"
		if lastErr.Credited {
			credited = "已到账"
		}
		line("最近错误：[%s] %s - %s（步骤 %d · 模式 %s · 额度 %s）",
			lastErr.Kind, lastErr.Title, lastErr.Message, lastErr.Step, lastErr.Mode, credited)
	} else {
		line("最近错误：无")
	}
	line("---- 最近 30 行日志 ----")
	for _, l := range tailLines(filepath.Join(a.LogDir(), "redemption.log"), 30) {
		line("%s", l)
	}
	return b.String()
}

func yesNo(v bool) string {
	if v {
		return "是"
	}
	return "否"
}

func windowsVersion() string {
	v := windows.RtlGetVersion()
	name := fmt.Sprintf("Windows %d", v.MajorVersion)
	if v.MajorVersion == 10 && v.BuildNumber >= 22000 {
		name = "Windows 11"
	}
	return fmt.Sprintf("%s %d", name, v.BuildNumber)
}

func webview2Version() string {
	v, err := webviewloader.GetAvailableCoreWebView2BrowserVersionString("")
	if err != nil || v == "" {
		return "未检测到"
	}
	return v
}

// tailLines 读文件最后 n 行（只读末尾 64KB，日志再大也不慢）。
func tailLines(path string, n int) []string {
	f, err := os.Open(path)
	if err != nil {
		return []string{"（没有日志）"}
	}
	defer f.Close()
	const max = 64 << 10
	st, err := f.Stat()
	if err != nil {
		return nil
	}
	off := st.Size() - max
	if off < 0 {
		off = 0
	}
	if _, err := f.Seek(off, io.SeekStart); err != nil {
		return nil
	}
	data, _ := io.ReadAll(f)
	lines := strings.Split(strings.ReplaceAll(strings.TrimRight(string(data), "\r\n"), "\r\n", "\n"), "\n")
	if off > 0 && len(lines) > 0 {
		lines = lines[1:] // 第一行可能被截断
	}
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}
