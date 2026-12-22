//go:build !darwin

package app

import "github.com/wailsapp/wails/v2/pkg/runtime"

// setDock puts the badge in the window title, which the taskbar or the window list shows: there is no Dock.
func (a *App) setDock(label string) {
	if a.ctx == nil || label == a.dock {
		return
	}
	a.dock = label
	title := "Maestro"
	if label != "" {
		title += " (" + label + ")"
	}
	runtime.WindowSetTitle(a.ctx, title)
}

// bounce does nothing: the notification already asks for attention.
func (a *App) bounce() {}
