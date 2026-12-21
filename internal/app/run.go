package app

import (
	"fmt"
	"io/fs"

	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/options/mac"
)

// Run opens the window and returns when it is closed.
func Run(assets fs.FS, version string) error {
	a := NewApp()
	a.version = version
	icon, _ := fs.ReadFile(assets, "frontend/dist/icon.png")
	return wails.Run(&options.App{
		Title:       "Maestro",
		Width:       1100,
		Height:      760,
		AssetServer: &assetserver.Options{Assets: assets, Handler: a},
		OnStartup:   a.startup,
		OnShutdown:  a.shutdown,
		Bind:        []any{a},
		// The red button hides the app, as Mail does: agents, the Dock badge and staying awake go on; ⌘Q quits.
		HideWindowOnClose: true,
		// Without an Edit menu macOS sends no copy, paste or undo shortcuts to the window.
		// No title bar: the window buttons sit on the sidebar, like in Mail or Notes. See the top of style.css.
		Mac: &mac.Options{TitleBar: mac.TitleBarHiddenInset(), About: &mac.AboutInfo{
			Title:   "Maestro",
			Message: fmt.Sprintf("Versão %s\n\nConverse com um PM e acompanhe os agentes do Claude Code.\n\ngithub.com/stolato/maestro-ai\nLicença MIT", version),
			Icon:    icon,
		}},
		Menu: menu.NewMenuFromItems(menu.AppMenu(), menu.EditMenu(), menu.WindowMenu()),
	})
}

func (a *App) Version() string { return a.version }
