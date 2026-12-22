package app

import (
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/linux"
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// platformOptions: closing the window quits, since there is no Dock to bring it back. The PMs and agents run on
// their own and are found again on the next start. Opening the app again shows the window that is already open.
func (a *App) platformOptions(o *options.App, icon []byte) {
	o.Linux = &linux.Options{Icon: icon, ProgramName: "maestro", WindowIsTranslucent: false}
	o.SingleInstanceLock = &options.SingleInstanceLock{
		UniqueId: "com.github.stolato.maestro-ai",
		OnSecondInstanceLaunch: func(options.SecondInstanceData) {
			runtime.WindowUnminimise(a.ctx)
			runtime.WindowShow(a.ctx)
		},
	}
}
