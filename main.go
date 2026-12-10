package main

import (
	"context"
	"embed"
	"log"
	"os"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	wailsWindows "github.com/wailsapp/wails/v2/pkg/options/windows"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"epoch/internal/config"
)

// assets embeds the compiled React application.
//
//go:embed all:frontend/dist
var assets embed.FS

// appIcon is shown in the window and used by the tray.
//
//go:embed build/appicon.png
var appIcon []byte

// trayIconData is a multi-size ICO for the notification area.
//
//go:embed build/tray.ico
var trayIconData []byte

func main() {
	configureLogging()
	app := NewApp()

	err := wails.Run(&options.App{
		Title:            "Epoch",
		Width:            1360,
		Height:           860,
		MinWidth:         1024,
		MinHeight:        640,
		DisableResize:    false,
		Frameless:        false,
		StartHidden:      false,
		HideWindowOnClose: false,
		BackgroundColour: &options.RGBA{R: 9, G: 9, B: 11, A: 1},
		AssetServer: &assetserver.Options{
			Assets: assets,
		},
		OnStartup:     app.startup,
		OnShutdown:    app.shutdown,
		OnBeforeClose: app.beforeClose,
		Bind: []interface{}{
			app,
		},
		Windows: &wailsWindows.Options{
			WebviewIsTransparent: false,
			WindowIsTranslucent:  false,
			Theme:                wailsWindows.Dark,
			ZoomFactor:           1.0,
		},
		SingleInstanceLock: &options.SingleInstanceLock{
			UniqueId: "epoch-desktop-7f3c1a",
			OnSecondInstanceLaunch: func(_ options.SecondInstanceData) {
				if app.ctx == nil {
					return
				}
				wailsruntime.WindowUnminimise(app.ctx)
				wailsruntime.WindowShow(app.ctx)
			},
		},
	})
	if err != nil {
		log.Printf("epoch: fatal: %v", err)
		os.Exit(1)
	}
}

// configureLogging writes diagnostics to ~/.epoch/logs/epoch.log.
func configureLogging() {
	path, err := config.LogPath()
	if err != nil {
		log.SetFlags(log.LstdFlags | log.Lshortfile)
		return
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		log.SetFlags(log.LstdFlags | log.Lshortfile)
		return
	}
	log.SetOutput(file)
	log.SetFlags(log.LstdFlags | log.Lshortfile)
}

// beforeClose keeps the app alive in the tray when the user asked for it.
func (a *App) beforeClose(ctx context.Context) bool {
	if a.keepInTray() {
		wailsruntime.WindowHide(ctx)
		return true
	}
	return false
}
