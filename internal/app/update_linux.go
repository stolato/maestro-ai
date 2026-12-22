package app

import (
	"errors"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

const releasesPage = "https://github.com/stolato/maestro-ai/releases/latest"

// Update opens the release page: on Linux the app is installed by a package manager or by hand, not replaced in place.
func (a *App) Update() error {
	if a.NewVersion() == "" {
		return errors.New("esta já é a versão mais nova")
	}
	runtime.BrowserOpenURL(a.ctx, releasesPage)
	return nil
}
