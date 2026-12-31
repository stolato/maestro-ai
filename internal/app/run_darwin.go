package app

import (
	"fmt"

	"github.com/wailsapp/wails/v2/pkg/menu"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/mac"

	"github.com/stolato/maestro-ai/internal/lang"
)

func (a *App) platformOptions(o *options.App, icon []byte) {
	// The red button hides the app, as Mail does: agents, the Dock badge and staying awake go on; ⌘Q quits.
	o.HideWindowOnClose = true
	// Without an Edit menu macOS sends no copy, paste or undo shortcuts to the window.
	// No title bar: the window buttons sit on the sidebar, like in Mail or Notes. See the top of style.css.
	o.Mac = &mac.Options{TitleBar: mac.TitleBarHiddenInset(), About: &mac.AboutInfo{
		Title:   "Maestro",
		Message: fmt.Sprintf(lang.T("Versão %s\n\nConverse com um PM e acompanhe os agentes do Claude Code.\n\ngithub.com/stolato/maestro-ai\nLicença MIT"), a.version),
		Icon:    icon,
	}}
	o.Menu = menu.NewMenuFromItems(menu.AppMenu(), menu.EditMenu(), menu.WindowMenu())
}
