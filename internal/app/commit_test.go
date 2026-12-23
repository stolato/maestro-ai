package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// repo makes a repository with one commit, whose user does not depend on the machine.
func repo(t *testing.T, files map[string]string) (dir string, write func(name, text string), git func(args ...string) string) {
	t.Setenv("CLAUDE_AGENTS_DIR", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	dir = t.TempDir()
	write = func(name, text string) {
		os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git = func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatal(string(out))
		}
		return strings.TrimSpace(string(out))
	}
	git("init", "-q")
	git("config", "user.name", "t")
	git("config", "user.email", "t@t")
	for name, text := range files {
		write(name, text)
	}
	git("add", ".")
	git("commit", "-q", "-m", "x")
	return
}

func change(t *testing.T, a *App, path string) Change {
	t.Helper()
	for _, c := range a.Changes() {
		if c.Path == path {
			return c
		}
	}
	t.Fatalf("%s is not in the changes: %+v", path, a.Changes())
	return Change{}
}

func TestCommit(t *testing.T) {
	dir, write, git := repo(t, map[string]string{"a.txt": "um\n", "b.txt": "um\n", "gone.txt": "x\n", "staged.txt": "um\n"})
	a := &App{project: dir}
	write("a.txt", "dois\n")
	write("b.txt", "dois\n")
	write("staged.txt", "dois\n")
	write("-novo ç [id].txt", "novo\n")
	write("outro.txt", "novo\n")
	os.Remove(filepath.Join(dir, "gone.txt"))
	git("add", "staged.txt")
	files := []Change{change(t, a, "a.txt"), change(t, a, "gone.txt"), change(t, a, "-novo ç [id].txt")}

	// A hook that refuses leaves everything as it was.
	before := git("status", "--porcelain")
	hook := filepath.Join(dir, ".git/hooks/pre-commit")
	os.MkdirAll(filepath.Dir(hook), 0o700)
	os.WriteFile(hook, []byte("#!/bin/sh\necho nao passou >&2\nexit 1\n"), 0o700)
	if err := a.Commit(dir, files, "m"); err == nil || !strings.Contains(err.Error(), "nao passou") {
		t.Errorf("hook: %v", err)
	}
	if now := git("status", "--porcelain"); now != before {
		t.Errorf("after a refused commit:\n%s\nwant\n%s", now, before)
	}
	os.Remove(hook)

	if err := a.Commit(dir, files, "-Assunto\n\n#12 corpo"); err != nil {
		t.Fatal(err)
	}
	if m := git("log", "-1", "--format=%B"); m != "-Assunto\n\n#12 corpo" {
		t.Errorf("message: %q", m)
	}
	if left := git("status", "--porcelain"); left != "M b.txt\nM  staged.txt\n?? outro.txt" {
		t.Errorf("left: %q", left)
	}

	shown := change(t, a, "b.txt")
	write("b.txt", "mudou de novo\n")
	if err := a.Commit(dir, []Change{shown}, "m"); err == nil {
		t.Error("committed a file that changed after it was shown")
	}
	if a.Commit(dir, []Change{change(t, a, "b.txt")}, " ") == nil || a.Commit(dir, nil, "m") == nil || a.Commit("/", []Change{change(t, a, "b.txt")}, "m") == nil {
		t.Error("committed without a message, a file or the right project")
	}
}

func TestDiscard(t *testing.T) {
	dir, write, git := repo(t, map[string]string{"a.txt": "um\n", "gone.txt": "x\n", ".gitignore": ".env\n"})
	a := &App{project: dir}
	write("a.txt", "dois\n")
	write("sub/novo.txt", "novo\n")
	write("staged.txt", "staged\n")
	write(".env", "SECRET")
	os.Remove(filepath.Join(dir, "gone.txt"))
	git("add", "staged.txt")

	shown := change(t, a, "a.txt")
	write("a.txt", "agente mudou\n")
	if _, err := a.Discard(dir, shown); err == nil {
		t.Error("discarded a file that changed after it was shown")
	}
	for path, want := range map[string]string{"a.txt": "agente mudou\n", "sub/novo.txt": "novo\n", "staged.txt": "staged\n", "gone.txt": ""} {
		backup, err := a.Discard(dir, change(t, a, path))
		if err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if b, _ := os.ReadFile(backup); string(b) != want {
			t.Errorf("copy of %s: %q", path, b)
		}
	}
	if left := git("status", "--porcelain"); left != "" {
		t.Errorf("left: %q", left)
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(b) != "um\n" {
		t.Errorf("a.txt: %q", b)
	}
	for _, path := range []string{".env", "../x"} {
		if _, err := a.Discard(dir, Change{Path: path, Status: "new"}); err == nil {
			t.Errorf("discarded %s", path)
		}
	}
}

// The project may be a folder of a larger repository.
func TestCommitInSubfolder(t *testing.T) {
	root, write, git := repo(t, map[string]string{"app/a.txt": "um\n", "a.txt": "um\n"})
	write("app/a.txt", "dois\n")
	write("a.txt", "dois\n")
	a := &App{project: filepath.Join(root, "app")}
	c := change(t, a, "a.txt")
	if c.Status != "changed" || len(a.Changes()) != 1 {
		t.Fatalf("changes: %+v", a.Changes())
	}
	if err := a.Commit(a.project, []Change{c}, "m"); err != nil {
		t.Fatal(err)
	}
	if left := git("status", "--porcelain"); left != "M a.txt" {
		t.Errorf("left: %q", left)
	}
}

func TestPrompts(t *testing.T) {
	t.Setenv("CLAUDE_AGENTS_DIR", t.TempDir())
	a := &App{}
	if list, err := a.Prompts(); err != nil || list == nil || len(list) != 0 {
		t.Fatalf("%v %v", list, err)
	}
	good := []Prompt{{"testar", "rode os testes", ""}, {"testar", "make test", "/p"}}
	if err := a.SavePrompts(good); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Prompt{{"", "x", ""}, {"a b", "x", ""}, {"a", " ", ""}, {"Testar", "x", ""}} {
		if a.SavePrompts(append(good[:2:2], bad)) == nil {
			t.Errorf("saved %+v", bad)
		}
	}
	if list, _ := a.Prompts(); len(list) != 2 || list[1] != good[1] {
		t.Errorf("%+v", list)
	}
	os.WriteFile(promptsFile(), []byte("{"), 0o600)
	if _, err := a.Prompts(); err == nil {
		t.Error("a broken file must not look like an empty list: saving would erase it")
	}
}
