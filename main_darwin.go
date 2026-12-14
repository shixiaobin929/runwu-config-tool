//go:build darwin

package main

import (
	"embed"
	"os"
	"path/filepath"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"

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
		Width:     850,
		Height:    700,
		MinWidth:  800,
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
	})

	if err != nil {
		// macOS 版本启动失败提示
		println("启动失败：" + err.Error())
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
