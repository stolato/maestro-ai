package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestCheck(t *testing.T) {
	dir, write, _ := repo(t, map[string]string{"a.txt": "um\n"})
	a := &App{project: dir, procs: map[string]*proc{}}
	state := func() Check {
		t.Helper()
		c, err := a.CheckState(dir)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	ends := func(want string) {
		t.Helper()
		eventually(t, want, func() bool { return state().Status == want })
	}
	runs := func() int {
		b, _ := os.ReadFile(filepath.Join(dir, ".git", "runs"))
		return strings.Count(string(b), "x")
	}
	p := &proc{sid: "s", project: dir}
	a.checkAfter(p)
	if a.RunCheck(dir, "s") == nil || state().Status != "" {
		t.Error("ran without a command")
	}

	a.SetCheck(dir, `echo x >> .git/runs; printf '\033[31mruim\033[0m\n'; exit 3`)
	a.checkAfter(p)
	ends("failed")
	if c := state(); c.Output != "ruim\n\nexit status 3" || c.Stale {
		t.Errorf("%+v", c)
	}
	a.checkAfter(p)
	if state().Status != "failed" || runs() != 1 {
		t.Error("ran again with nothing changed")
	}
	write("a.txt", "dois\n")
	if !state().Stale {
		t.Error("the result is from before the change")
	}
	a.checkAfter(p)
	eventually(t, "second run", func() bool { return runs() == 2 && state().Status == "failed" })

	if err := a.Commit(dir, a.Changes(), "m"); err != nil || state().Stale {
		t.Errorf("a commit changes no file: %v %+v", err, state())
	}

	// A new command says nothing about the old result. Stopping also ends what the command started.
	a.SetCheck(dir, "sleep 30 & echo $! > .git/pid; wait")
	if state().Status != "" {
		t.Error("the result of another command is shown")
	}
	start := time.Now()
	if err := a.RunCheck(dir, "s"); err != nil {
		t.Fatal(err)
	}
	if a.RunCheck(dir, "s") == nil {
		t.Error("two at once")
	}
	eventually(t, "child", func() bool { b, _ := os.ReadFile(filepath.Join(dir, ".git/pid")); return len(b) > 1 })
	a.stopChecks()
	if state().Status != "stopped" || time.Since(start) > 5*time.Second {
		t.Errorf("%+v", state())
	}
	a.SetCheck(dir, "")
	if c := state(); c != (Check{}) {
		t.Errorf("%+v", c)
	}
}

func TestCheckRunsAfterTheTurn(t *testing.T) {
	dir, _, _ := repo(t, map[string]string{"a.txt": "um\n"})
	t.Setenv("HOME", t.TempDir())
	p := &proc{sid: "s", project: dir, live: true, busy: true}
	a := &App{project: dir, procs: map[string]*proc{"s": p}}
	a.SetCheck(dir, "true")
	status := func() string { c, _ := a.CheckState(dir); return c.Status }
	a.handle(p, []byte(`{"type":"result","subtype":"success","result":"ok"}`))
	a.watch(time.Now())
	if status() != "" {
		t.Error("an agent that ends may still wake the PM")
	}
	p.pending = []Request{{ID: "r"}}
	a.watch(time.Now().Add(time.Minute))
	if status() != "" {
		t.Error("ran while the PM waits for an answer")
	}
	p.pending = nil
	a.watch(time.Now().Add(time.Minute))
	eventually(t, "check", func() bool { return status() == "ok" })
	a.keepAwake(false)
}
