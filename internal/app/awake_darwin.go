package app

import (
	"os/exec"
	"strconv"
)

// awakeCommand: -d keeps the screen on too, -w ends caffeinate with the app.
func awakeCommand(pid int) *exec.Cmd {
	return exec.Command("caffeinate", "-d", "-i", "-w", strconv.Itoa(pid))
}

func stopAwake(cmd *exec.Cmd) { cmd.Process.Kill() }
