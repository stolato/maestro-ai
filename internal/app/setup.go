package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/stolato/maestro-ai/internal/lang"
)

// Setup tells the welcome screen what is still missing.
type Setup struct {
	Claude   string `json:"claude"` // version, empty when Claude Code is not installed
	LoggedIn bool   `json:"loggedIn"`
	Project  string `json:"project"`
}

// The official installer: it puts Claude Code in ~/.local/bin and needs no administrator.
var installScript = "curl -fsSL https://claude.ai/install.sh | bash"

// claudePath also finds a Claude Code installed after the app opened, which the PATH read at startup lacks.
func claudePath() string {
	if p, err := exec.LookPath("claude"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	local := filepath.Join(home, ".local", "bin")
	if _, err := os.Stat(filepath.Join(local, "claude")); err != nil {
		return ""
	}
	os.Setenv("PATH", local+string(os.PathListSeparator)+os.Getenv("PATH"))
	return filepath.Join(local, "claude")
}

func quick(name string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, name, args...).Output()
}

func (a *App) Setup() Setup {
	s := Setup{Project: a.Project()}
	claude := claudePath()
	if claude == "" {
		return s
	}
	out, _ := quick(claude, "--version")
	if s.Claude, _, _ = strings.Cut(strings.TrimSpace(string(out)), " "); s.Claude == "" {
		s.Claude = "?"
	}
	// Not logged in exits with 1, but still prints the JSON.
	out, _ = quick(claude, "auth", "status", "--json")
	var auth struct {
		LoggedIn bool `json:"loggedIn"`
	}
	json.Unmarshal(out, &auth)
	s.LoggedIn = auth.LoggedIn
	return s
}

func (a *App) InstallClaude() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, "/bin/bash", "-c", installScript).CombinedOutput()
	if err != nil {
		text := strings.TrimSpace(string(out))
		if len(text) > 600 {
			text = "…" + text[len(text)-600:]
		}
		return fmt.Errorf(lang.T("a instalação falhou: %v\n%s"), err, text)
	}
	if claudePath() == "" {
		return lang.Error("a instalação terminou, mas o comando claude não apareceu")
	}
	return nil
}

// Login opens a terminal on the sign-in of Claude Code: it needs a browser and a terminal, so it cannot run inside the app.
func (a *App) Login() error {
	claude := claudePath()
	if claude == "" {
		return lang.Error("instale o Claude Code primeiro")
	}
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	script := filepath.Join(configDir(), "login.command")
	quoted := "'" + strings.ReplaceAll(claude, "'", `'\''`) + "'"
	body := "#!/bin/sh\nclear\n" + quoted + " auth login && echo && echo '" + lang.T("Pronto. Pode voltar ao Maestro.") + "'\n"
	if err := os.WriteFile(script, []byte(body), 0o700); err != nil {
		return err
	}
	return openTerminal(script)
}
