//go:build windows

package main

import (
	"log"

	"github.com/energye/systray"
	wailsruntime "github.com/wailsapp/wails/v2/pkg/runtime"
)

// keepInTray reports whether closing the window should hide it instead of
// quitting.
func (a *App) keepInTray() bool {
	a.mu.RLock()
	st := a.store
	a.mu.RUnlock()
	if st == nil {
		return false
	}
	settings, err := st.Settings()
	if err != nil {
		return false
	}
	return settings.CloseToTray
}

// startTray installs the notification-area icon. It is safe to call once.
func (a *App) startTray() {
	onReady := func() {
		systray.SetIcon(trayIconData)
		systray.SetTooltip("Epoch — database snapshots")

		open := systray.AddMenuItem("Open Epoch", "Show the main window")
		status := systray.AddMenuItem("Local & remote snapshots", "Epoch is running")
		status.Disable()
		systray.AddSeparator()
		quit := systray.AddMenuItem("Quit Epoch", "Exit completely")

		open.Click(func() {
			if a.ctx == nil {
				return
			}
			wailsruntime.WindowUnminimise(a.ctx)
			wailsruntime.WindowShow(a.ctx)
		})
		quit.Click(func() {
			systray.Quit()
			if a.ctx != nil {
				wailsruntime.Quit(a.ctx)
			}
		})
	}
	onExit := func() {}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("tray: recovered: %v", r)
			}
		}()
		systray.Run(onReady, onExit)
	}()
}
