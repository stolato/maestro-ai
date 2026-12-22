package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// A stand-in for the CLI: asks permission for every message and finishes the turn when it is answered.
const fakeClaude = `#!/bin/sh
[ "$1" = agents ] && { echo '[]'; exit; }
while read -r line; do case "$line" in
*'"type":"user"'*) echo '{"type":"system","subtype":"init"}'; echo '{"type":"control_request","request_id":"r1","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"ls"}}}';;
*control_response*) echo '{"type":"result","subtype":"success","result":"ok"}';;
*crash*) echo 'boom' >&2; exit 3;;
esac; done
`

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("timed out: " + what)
}

func TestPMSurvivesTheWindow(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_AGENTS_DIR", filepath.Join(home, "cfg"))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	os.WriteFile(filepath.Join(bin, "claude"), []byte(fakeClaude), 0o700)
	window := func() *App {
		a := &App{project: home, procs: map[string]*proc{}, outside: map[string]external{}, errs: map[string]string{}}
		a.attach()
		return a
	}
	const sid = "11111111-2222-3333-4444-555555555555"

	first := window()
	if err := first.Send(sid, "oi"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "request", func() bool { return len(first.State(sid).Pending) == 1 })
	pid := first.procs[sid].pid
	t.Cleanup(func() { syscall.Kill(pid, syscall.SIGKILL) })
	first.releaseIdle()
	if syscall.Kill(pid, 0) != nil {
		t.Fatal("a PM waiting for the user must not be ended")
	}

	second := window()
	eventually(t, "replayed request", func() bool { s := second.State(sid); return s.Owner == "app" && s.Busy && len(s.Pending) == 1 })
	if err := second.Answer(sid, "r1", true, nil); err != nil {
		t.Fatal(err)
	}
	eventually(t, "end of turn", func() bool { return !second.State(sid).Busy })

	third := window()
	eventually(t, "replay", func() bool { third.mu.Lock(); defer third.mu.Unlock(); return third.procs[sid].live })
	if s := third.State(sid); s.Busy || len(s.Pending) != 0 {
		t.Fatalf("the answer was not replayed: %+v", s)
	}
	third.releaseIdle()
	eventually(t, "idle PM ended", func() bool { return third.State(sid).Owner == "" })
	if e := third.State(sid).Error; e != "" {
		t.Errorf("a normal end is not an error: %s", e)
	}

	if err := third.Send(sid, "oi"); err != nil {
		t.Fatal(err)
	}
	third.controlPM(sid, map[string]any{"subtype": "crash"})
	eventually(t, "crash report", func() bool { return strings.Contains(third.State(sid).Error, "boom") })
	if left, _ := filepath.Glob(runFile("*", ".*")); len(left) != 0 {
		t.Errorf("files left behind: %v", left)
	}
}

func TestChanges(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) { os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600) }
	git := func(args ...string) {
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	git("init")
	write("a.txt", "um\ndois\n")
	write("gone.txt", "x\n")
	write(".gitignore", ".env")
	git("add", ".")
	git("commit", "-m", "x")
	write("a.txt", "um\ntrês\nquatro\n")
	write("novo ç [id].ts", "olá\n")
	write(".env", "SECRET")
	os.Remove(filepath.Join(dir, "gone.txt"))
	a := &App{project: dir}
	got := map[string]Change{}
	for _, c := range a.Changes() {
		got[c.Path] = c
	}
	if c := got["a.txt"]; len(got) != 3 || c.Added != 2 || c.Removed != 1 || got["gone.txt"].Status != "deleted" || got["novo ç [id].ts"].Status != "new" {
		t.Errorf("changes: %+v", got)
	}
	for path, want := range map[string]string{"a.txt": "+três", "novo ç [id].ts": "+olá", "gone.txt": "-x"} {
		if d, err := a.FileDiff(path); err != nil || !strings.Contains(d, want) {
			t.Errorf("diff of %s: %q %v", path, d, err)
		}
	}
	for _, path := range []string{".env", "/etc/hosts", "../x"} {
		if d, _ := a.FileDiff(path); d != "" {
			t.Errorf("%s must not be shown: %q", path, d)
		}
	}
}

func TestStartRefusesSessionOpenElsewhere(t *testing.T) {
	a := &App{procs: map[string]*proc{}, outside: map[string]external{"s": {}}, errs: map[string]string{}}
	if _, err := a.start("s", ""); err == nil || len(a.procs) != 0 {
		t.Fatal("two processes would write to the same conversation")
	}
}
