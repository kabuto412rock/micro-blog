package main

import (
	"embed"
	"log"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

//go:embed all:frontend/dist
var assets embed.FS

func main() {
	app := newApp()
	err := wails.Run(&options.App{
		Title:            "microblog 紀錄",
		Width:            1100,
		Height:           720,
		MinWidth:         640,
		MinHeight:        480,
		BackgroundColour: options.NewRGB(245, 244, 240),
		AssetServer:      &assetserver.Options{Assets: assets},
		OnStartup:        app.startup,
		OnBeforeClose:    app.beforeClose,
		OnShutdown:       app.shutdown,
		Bind:             []any{app},
		// 再次開啟時回到已開啟的視窗，避免兩個視窗同時修改同一篇
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId:               "com.github.kabuto412rock.micro-blog",
			OnSecondInstanceLaunch: app.secondInstance,
		},
	})
	if err != nil {
		log.Fatal(err)
	}
}
