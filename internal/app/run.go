package app

import (
	"io/fs"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
)

// Run opens the window and returns when it is closed.
func Run(assets fs.FS, version string) error {
	a := NewApp()
	a.version = version
	icon, _ := fs.ReadFile(assets, "frontend/dist/icon.png")
	o := &options.App{
		Title:         "Maestro",
		Width:         1100,
		Height:        760,
		AssetServer:   &assetserver.Options{Assets: assets, Handler: a},
		OnStartup:     a.startup,
		OnShutdown:    a.shutdown,
		OnBeforeClose: a.keepEditing,
		Bind:          []any{a},
	}
	a.platformOptions(o, icon)
	return wails.Run(o)
}

func (a *App) Version() string { return a.version }
