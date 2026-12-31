package app

import (
	"os"
	"os/exec"

	"github.com/stolato/maestro-ai/internal/lang"
)

// terminals in the order they are tried, each with what comes before the command to run.
var terminals = [][]string{
	{"xdg-terminal-exec"},
	{"x-terminal-emulator", "-e"},
	{"ghostty", "-e"},
	{"alacritty", "-e"},
	{"kitty"},
	{"foot"},
	{"wezterm", "start", "--"},
	{"gnome-terminal", "--"},
	{"konsole", "-e"},
	{"xfce4-terminal", "-x"},
	{"xterm", "-e"},
}

// openTerminal runs script in a new terminal window, which waits for Enter so the user can read how it ended.
func openTerminal(script string) error {
	hold := []string{"sh", "-c", `"$0"; printf '\n%s ' '` + lang.T("Enter para fechar.") + `'; read _`, script}
	list := terminals
	if t := os.Getenv("TERMINAL"); t != "" {
		list = append([][]string{{t, "-e"}}, list...)
	}
	for _, t := range list {
		if _, err := exec.LookPath(t[0]); err != nil {
			continue
		}
		cmd := exec.Command(t[0], append(t[1:], hold...)...)
		if err := cmd.Start(); err != nil {
			continue
		}
		go cmd.Wait() // the terminal stays open after Login returns
		return nil
	}
	return lang.Error("não encontrei um terminal: rode \"claude auth login\" em um terminal")
}
