package app

import (
	"os/exec"
	"strconv"
)

// awakeCommand: -w ends caffeinate with the app.
func awakeCommand(pid int) *exec.Cmd {
	return exec.Command("caffeinate", "-i", "-w", strconv.Itoa(pid))
}

func stopAwake(cmd *exec.Cmd) { cmd.Process.Kill() }
