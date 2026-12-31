package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/stolato/maestro-ai/internal/lang"
)

// A command the user chose for each project, such as its tests, runs when a PM finishes and something changed.
// It is kept out of the project, so a repository cannot bring a command that runs by itself.

const (
	checkLimit = 15 * time.Minute
	maxOutput  = 64 << 10
)

type Check struct {
	Command string `json:"command"`
	Status  string `json:"status"` // "" before the first run | running | ok | failed | stopped
	Output  string `json:"output"` // the end of it
	At      int64  `json:"at"`     // when it started or ended
	Stale   bool   `json:"stale"`  // the project changed since
}

// checking is the last run in a project. Guarded by App.mu.
type checking struct {
	Check
	cancel context.CancelFunc
	output *tail
	seen   string // the project as it was checked
	ended  chan struct{}
}

// tail keeps the last bytes written to it.
type tail struct {
	mu sync.Mutex
	b  []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.b = append(t.b, p...); len(t.b) > 2*maxOutput {
		t.b = append([]byte(nil), t.b[len(t.b)-maxOutput:]...)
	}
	return len(p), nil
}

var terminalCodes = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\r+(\n)`)

func (t *tail) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	b := t.b[max(0, len(t.b)-maxOutput):]
	return strings.TrimSpace(terminalCodes.ReplaceAllString(strings.ToValidUTF8(string(b), ""), "$1"))
}

func checksFile() string { return filepath.Join(configDir(), "checks.json") }

func checkCommands() (map[string]string, error) { return readCommands(checksFile()) }

func readCommands(file string) (map[string]string, error) {
	m := map[string]string{}
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return m, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	return m, err
}

// SetCheck chooses the command of a project; empty turns it off.
func (a *App) SetCheck(dir, command string) error { return saveCommand(checksFile(), dir, command) }

func saveCommand(file, dir, command string) error {
	m, err := readCommands(file)
	if err != nil {
		return err
	}
	if m[dir] = strings.TrimSpace(command); m[dir] == "" {
		delete(m, dir)
	}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	return os.WriteFile(file, b, 0o600)
}

// CheckState tells the command of a project and how its last run went.
func (a *App) CheckState(dir string) (Check, error) {
	m, err := checkCommands()
	if err != nil {
		return Check{}, err
	}
	a.mu.Lock()
	c, out, seen := a.checks[dir], Check{}, ""
	if c != nil {
		out, seen = c.Check, c.seen
		out.Output = c.output.String()
	}
	a.mu.Unlock()
	if out.Command != m[dir] && out.Status != "running" {
		return Check{Command: m[dir]}, nil // what ran was another command
	}
	out.Command = m[dir]
	out.Stale = (out.Status == "ok" || out.Status == "failed") && seen != fingerprint(dir)
	return out, nil
}

// fingerprint changes when a commit is made or a file not committed changes. Empty outside a git repository.
func fingerprint(dir string) string {
	head, err := gitIn(dir, "rev-parse", "HEAD")
	if err != nil {
		return ""
	}
	b, _ := json.Marshal(changesIn(dir))
	return string(head) + string(b)
}

// stillChecked keeps the result of a check after a commit, which changes no file. before is the project until then.
func (a *App) stillChecked(dir, before string) {
	now := fingerprint(dir)
	a.mu.Lock()
	defer a.mu.Unlock()
	if c := a.checks[dir]; c != nil && c.seen == before {
		c.seen = now
	}
}

// RunCheck starts the check now. sid is the conversation told about the result.
func (a *App) RunCheck(dir, sid string) error {
	m, err := checkCommands()
	if err != nil {
		return err
	}
	if m[dir] == "" {
		return lang.Error("escolha o comando da verificação")
	}
	return a.runCheck(&proc{sid: sid, project: dir}, m[dir])
}

func (a *App) runCheck(p *proc, command string) error {
	return a.runCommand(p, p.project, command, lang.T("verificação passou"), lang.T("verificação falhou"))
}

// runCommand runs a command of the user in the project of p, as the only one with this key.
func (a *App) runCommand(p *proc, key, command, passed, failed string) error {
	dir := p.project
	ctx, cancel := context.WithTimeout(context.Background(), checkLimit)
	c := &checking{Check: Check{Command: command, Status: "running", At: time.Now().UnixMilli()}, cancel: cancel, output: &tail{}, ended: make(chan struct{})}
	a.mu.Lock()
	if old := a.checks[key]; old != nil && old.Status == "running" {
		a.mu.Unlock()
		cancel()
		return lang.Error("o comando já está rodando")
	}
	if a.checks == nil {
		a.checks = map[string]*checking{}
	}
	a.checks[key] = c
	a.mu.Unlock()

	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.Dir, cmd.Stdout, cmd.Stderr = dir, c.output, c.output
	// In a group of its own, so that what the command started stops with it.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 2 * time.Second // something left in the background may hold the output open
	go func() {
		defer close(c.ended)
		defer cancel()
		before := fingerprint(dir)
		err := cmd.Run()
		after := fingerprint(dir)
		if errors.Is(err, exec.ErrWaitDelay) {
			err = nil // the command itself ended well
		}
		status := "ok"
		switch {
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			status = "failed"
			fmt.Fprintf(c.output, lang.T("\nParou: passou de %d minutos."), int(checkLimit.Minutes()))
		case ctx.Err() != nil:
			status = "stopped"
		case err != nil:
			status = "failed"
			fmt.Fprintf(c.output, "\n%v", err)
		}
		a.mu.Lock()
		// What the command itself wrote, such as formatted files, is not a reason to run again. What a PM wrote is.
		c.seen = after
		for _, x := range a.procs {
			if x.project == dir && a.working(x) {
				c.seen = before
			}
		}
		c.Status, c.At = status, time.Now().UnixMilli()
		a.mu.Unlock()
		switch status {
		case "ok":
			a.notify(p, passed, command)
		case "failed":
			a.notify(p, failed, command)
		}
	}()
	return nil
}

// checkAfter runs the check of a project whose PM finished, unless nothing changed since the last one.
func (a *App) checkAfter(p *proc) {
	m, err := checkCommands()
	if err != nil {
		log.Print("check: ", err)
	}
	command := m[p.project]
	if command == "" {
		return
	}
	now := fingerprint(p.project)
	a.mu.Lock()
	c := a.checks[p.project]
	same := c != nil && c.Command == command && c.Status != "stopped" && now != "" && c.seen == now
	a.mu.Unlock()
	if !same {
		if err := a.runCheck(p, command); err != nil {
			log.Print("check: ", err)
		}
	}
}

func (a *App) StopCheck(dir string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if c := a.checks[dir]; c != nil {
		c.cancel()
	}
}

// stopChecks ends all of them with the app: nobody would see the result.
func (a *App) stopChecks() {
	a.mu.Lock()
	var all []*checking
	for _, c := range a.checks {
		if c.Status == "running" {
			c.cancel()
			all = append(all, c)
		}
	}
	a.mu.Unlock()
	for _, c := range all {
		select {
		case <-c.ended:
		case <-time.After(3 * time.Second):
		}
	}
}
