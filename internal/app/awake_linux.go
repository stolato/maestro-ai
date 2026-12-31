package app

import (
	"os/exec"
	"strconv"
	"syscall"

	"github.com/stolato/maestro-ai/internal/lang"
)

// awakeCommand holds a logind sleep lock while tail waits for the app to end. logind ignores the lock when the lid
// closes, as caffeinate -i does on the Mac.
func awakeCommand(pid int) *exec.Cmd {
	cmd := exec.Command("systemd-inhibit", "--what=sleep", "--who=Maestro", "--why="+lang.T("Agentes trabalhando"), "--mode=block",
		"tail", "--pid="+strconv.Itoa(pid), "-f", "/dev/null")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	return cmd
}

// stopAwake ends systemd-inhibit and its tail together.
func stopAwake(cmd *exec.Cmd) { syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
