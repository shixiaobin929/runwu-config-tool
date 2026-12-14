//go:build windows

package main

import (
	"embed"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/windows"

	"runwu-newbie-gui/internal/clients"
	"runwu-newbie-gui/internal/localcfg"
	"runwu-newbie-gui/internal/version"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	// 版本只认本包：读 exe 同目录的「润物AI配置.json」。读不到时界面显示「请先解压」页。
	lc := loadLocalConfig()
	if lc.OK {
		version.ClientID = lc.Client
	}
	app := NewApp(lc)

	cid := clients.ID(version.ClientID)
	title := "润物AI 配置工具"
	if lc.OK {
		title += " · " + clients.Short(cid) + " 版"
	}

	err := wails.Run(&options.App{
		Title:     title,
		Width:     850, // 1060 减 20%（848 取整）：默认打开更窄
		Height:    700,
		MinWidth:  800, // 原最小 980 > 新默认宽，同步下调让初始尺寸生效
		MinHeight: 660,
		Frameless: true,
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		BackgroundColour: &options.RGBA{R: 244, G: 247, B: 245, A: 1},
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		Bind: []interface{}{
			app,
		},
		Windows: &windows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			DisableWindowIcon:    false,
			// exe 位于含中文等非 ASCII 字符的目录时，WebView2 默认数据目录解析会失败
			//（controller 创建报 800700aa）。显式指定 ASCII 路径兜底；按客户端分目录，
			//避免两颗 exe 共用同一 user data folder 互相锁。
			WebviewUserDataPath: webviewDataPath(cid),
		},
	})

	if err != nil {
		// 没有窗口可显示（最常见：用户机器缺 WebView2 Runtime）。
		// 纯 println 用户根本看不到——用 Win32 MessageBox 弹一个原生提示。
		msg := "启动失败：" + err.Error() +
			"\n\n多数情况是缺少 WebView2 运行时。请点击「确定」打开官方下载页安装后重试；" +
			"若仍失败，请联系商家客服。"
		messageBox(0, "润物AI 配置工具", msg, 0x00000040 /*MB_ICONINFORMATION*/)
		_ = openWebview2Page()
	}
}

// loadLocalConfig 定位 exe 并读取同目录配置文件。拿不到 exe 路径时按"缺失"处理。
func loadLocalConfig() localcfg.Result {
	exe, err := os.Executable()
	if err != nil {
		return localcfg.Result{Reason: localcfg.ReasonMissing, Detail: "无法定位程序路径：" + err.Error()}
	}
	if p, e := filepath.EvalSymlinks(exe); e == nil {
		exe = p
	}
	return localcfg.Load(exe, version.Supported, localcfg.TempDirs())
}

// webviewDataPath WebView2 用户数据目录：%LOCALAPPDATA%\RunwuWebView2-<client>。
// 读不到配置时 cid 为空，用 RunwuWebView2-none（只显示「请先解压」页）。
// 显式指定是为了绕开"exe 在非 ASCII 路径下 WebView2 controller 创建失败（800700aa）"的问题。
func webviewDataPath(cid clients.ID) string {
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		base = os.Getenv("APPDATA")
	}
	if base == "" {
		return "" // 空 = Wails 默认行为
	}
	name := string(cid)
	if name == "" {
		name = "none"
	}
	return filepath.Join(base, "RunwuWebView2-"+name)
}

// messageBox 调 user32.MessageBoxW 弹原生对话框（不依赖 GUI 已创建）。
func messageBox(hwnd uintptr, title, text string, flags uint32) int {
	t, _ := syscall.UTF16PtrFromString(title)
	c, _ := syscall.UTF16PtrFromString(text)
	ret, _, _ := procMessageBoxW.Call(
		uintptr(hwnd),
		uintptr(unsafe.Pointer(c)),
		uintptr(unsafe.Pointer(t)),
		uintptr(flags),
	)
	return int(ret)
}

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	procMessageBoxW   = user32.NewProc("MessageBoxW")
	shell32           = syscall.NewLazyDLL("shell32.dll")
	procShellExecuteW = shell32.NewProc("ShellExecuteW")
)

// openWebview2Page 用 ShellExecute 打开 WebView2 官方下载页。
func openWebview2Page() error {
	u, _ := syscall.UTF16PtrFromString("https://developer.microsoft.com/microsoft-edge/webview2/")
	op, _ := syscall.UTF16PtrFromString("open")
	ret, _, err := procShellExecuteW.Call(
		0,
		uintptr(unsafe.Pointer(op)),
		uintptr(unsafe.Pointer(u)),
		0, 0, 0 /*SW_SHOWNORMAL = 1，传 0 也可以*/)
	if ret == 0 {
		return err
	}
	return nil
}
