package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSetup(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	a := &App{project: "/p"}
	if s := a.Setup(); s != (Setup{Project: "/p"}) {
		t.Errorf("without Claude Code: %+v", s)
	}
	fake := func(loggedIn string) {
		os.WriteFile(filepath.Join(bin, "claude"), []byte(`#!/bin/sh
[ "$1" = --version ] && { echo "2.1.353 (Claude Code)"; exit; }
echo '{"loggedIn": `+loggedIn+`}'; [ `+loggedIn+` = true ]
`), 0o700)
	}
	fake("false")
	if s := a.Setup(); s.Claude != "2.1.353" || s.LoggedIn {
		t.Errorf("installed, not logged in: %+v", s)
	}
	fake("true")
	if s := a.Setup(); !s.LoggedIn {
		t.Errorf("logged in: %+v", s)
	}
}

func TestInstallClaude(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("PATH", "/usr/bin:/bin")
	old := installScript
	t.Cleanup(func() { installScript = old })
	a := &App{}

	installScript = "echo no network >&2; exit 7"
	if err := a.InstallClaude(); err == nil || !strings.Contains(err.Error(), "no network") {
		t.Errorf("the installer's own message must reach the user: %v", err)
	}
	installScript = `mkdir -p "$HOME/.local/bin" && printf '#!/bin/sh\necho "9.9.9 (Claude Code)"\n' > "$HOME/.local/bin/claude" && chmod +x "$HOME/.local/bin/claude"`
	if err := a.InstallClaude(); err != nil {
		t.Fatal(err)
	}
	if s := a.Setup(); s.Claude != "9.9.9" {
		t.Errorf("a fresh install must be found without restarting the app: %+v", s)
	}
}
