package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSwitchBranch(t *testing.T) {
	dir, write, git := repo(t, map[string]string{"a.txt": "um\n", "b.txt": "um\n"})
	a := &App{project: dir, procs: map[string]*proc{}, outside: map[string]external{}}
	remote := t.TempDir()
	git("init", "-q", "--bare", remote)
	git("branch", "-M", "main")
	git("remote", "add", "origin", remote)
	git("checkout", "-q", "-b", "delas")
	write("a.txt", "delas\n")
	git("commit", "-q", "-am", "x")
	git("push", "-q", "origin", "main", "delas")
	git("checkout", "-q", "main")
	git("branch", "-q", "-D", "delas")
	git("remote", "set-head", "origin", "main")
	text := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
	now := func() string { return git("branch", "--show-current") }

	if l := a.Branches(); len(l) != 2 || l[0] != (BranchName{"main", ""}) || l[1] != (BranchName{"delas", "origin"}) {
		t.Errorf("branches: %+v", l)
	}

	// A new one takes along what is not committed, and follows nothing until it is sent.
	write("b.txt", "meu\n")
	if err := a.SwitchBranch(dir, "feat/x", true); err != nil {
		t.Fatal(err)
	}
	if b := a.Branch(); now() != "feat/x" || text("b.txt") != "meu\n" || !b.New || b.Ahead != 0 {
		t.Errorf("new: %s %+v", now(), b)
	}
	for _, c := range []struct {
		name   string
		create bool
	}{{"main", true}, {"delas", true}, {"nada", false}, {"com espaço", true}, {"-f", true}, {"a..b", true}, {"", true}, {"@{-1}", false}, {"HEAD", true}} {
		if a.SwitchBranch(dir, c.name, c.create) == nil || now() != "feat/x" {
			t.Errorf("%+v must be refused", c)
		}
	}

	// One that is only in the remote comes here, unless it would overwrite something.
	write("a.txt", "meu\n")
	if err := a.SwitchBranch(dir, "delas", false); err == nil || !strings.Contains(err.Error(), "não commitou") || text("a.txt") != "meu\n" || now() != "feat/x" {
		t.Errorf("a file not committed: %v", err)
	}
	git("restore", "a.txt")
	if err := a.SwitchBranch(dir, "delas", false); err != nil {
		t.Fatal(err)
	}
	if now() != "delas" || text("a.txt") != "delas\n" || text("b.txt") != "meu\n" || git("config", "branch.delas.merge") != "refs/heads/delas" {
		t.Error("the branch of the remote must be here, following it")
	}

	a.outside["x"] = external{Status: "busy", Cwd: dir}
	if a.SwitchBranch(dir, "main", false) == nil || a.SwitchBranch(dir, "outra", true) == nil || a.SwitchBranch("/", "main", false) == nil {
		t.Error("changed the branch under someone at work, or in another project")
	}
}
