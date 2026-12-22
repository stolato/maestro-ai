package app

import "os/exec"

func openTerminal(script string) error { return exec.Command("open", "-a", "Terminal", script).Run() }
