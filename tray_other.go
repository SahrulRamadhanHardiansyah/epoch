//go:build !windows

package main

// keepInTray is unsupported outside Windows; closing the window quits.
func (a *App) keepInTray() bool { return false }

// startTray is a no-op on platforms without the tray implementation.
func (a *App) startTray() {}
