package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPull(t *testing.T) {
	dir, write, git := repo(t, map[string]string{"a.txt": "um\n", "b.txt": "um\n"})
	a := &App{project: dir, procs: map[string]*proc{}, outside: map[string]external{}}
	remote, other := t.TempDir(), t.TempDir()
	git("init", "-q", "--bare", "-b", "main", remote)
	git("branch", "-M", "main")
	git("remote", "add", "origin", remote)
	git("push", "-q", "origin", "main")
	git("clone", "-q", remote, other)
	// Someone else sends a commit.
	theirs := func(name, text string) {
		os.WriteFile(filepath.Join(other, name), []byte(text), 0o600)
		git("-C", other, "add", ".")
		git("-C", other, "-c", "user.name=o", "-c", "user.email=o@o", "commit", "-q", "-m", "Deles "+name)
		git("-C", other, "push", "-q", "origin", "main")
	}
	text := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
	fetch := func() Branch {
		t.Helper()
		if err := a.Fetch(dir); err != nil {
			t.Fatal(err)
		}
		return a.Branch()
	}

	theirs("a.txt", "dois\n")
	if b := a.Branch(); b.Behind != 0 {
		t.Errorf("before asking the remote: %+v", b)
	}
	b := fetch()
	if b.Behind != 1 || b.Ahead != 0 || len(b.Incoming) != 1 || b.Incoming[0] != "Deles a.txt" || text("a.txt") != "um\n" {
		t.Fatalf("after asking: %+v", b)
	}

	// Not while someone works here, in the app or in a terminal.
	a.outside["x"] = external{Status: "busy", Cwd: dir}
	if a.Pull(dir, b) == nil || text("a.txt") != "um\n" {
		t.Error("changed the files under someone at work")
	}
	a.outside["x"] = external{Status: "busy", Cwd: t.TempDir()}
	a.procs["y"] = &proc{sid: "y", project: dir, busy: true}
	if a.Pull(dir, b) == nil {
		t.Error("changed the files under the PM")
	}
	delete(a.procs, "y")

	// What is not committed is never lost, even if git is set to put it aside by itself.
	git("config", "merge.autoStash", "true")
	write("a.txt", "meu\n")
	write("b.txt", "meu\n")
	if err := a.Pull(dir, b); err == nil || !strings.Contains(err.Error(), "não commitou") || text("a.txt") != "meu\n" || a.Branch().Head != b.Head {
		t.Errorf("a file not committed: %v", err)
	}
	git("restore", "a.txt")
	theirs("c.txt", "novo\n")
	if err := a.Pull(dir, b); err != nil { // only what was shown
		t.Fatal(err)
	}
	if text("a.txt") != "dois\n" || text("b.txt") != "meu\n" || text("c.txt") != "" {
		t.Error("must bring what was shown and keep the rest")
	}
	if a.Pull(dir, b) == nil {
		t.Error("that is not what is there anymore")
	}

	// Commits on both sides: nothing is merged.
	git("commit", "-q", "-am", "Meu")
	b = fetch()
	if b.Ahead != 1 || b.Behind != 1 || a.Pull(dir, b) == nil || a.Branch().Head != b.Head {
		t.Errorf("both sides: %+v", b)
	}

	git("remote", "set-url", "origin", filepath.Join(remote, "nada"))
	if a.Fetch(dir) == nil {
		t.Error("a remote that does not answer must be told")
	}
}
