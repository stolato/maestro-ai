package app

import (
	"strings"
	"testing"
)

func TestPush(t *testing.T) {
	dir, write, git := repo(t, map[string]string{"a.txt": "um\n"})
	a := &App{project: dir}
	if b := a.Branch(); b.Remote != "" || b.Name == "" || a.Push(dir, b) == nil {
		t.Errorf("nowhere to send to: %+v", b)
	}
	remote := t.TempDir()
	git("init", "-q", "--bare", remote)
	git("branch", "-M", "main")
	git("remote", "add", "origin", remote)
	commit := func(name string) {
		write(name, name)
		git("add", ".")
		git("commit", "-q", "-m", "Muda "+name)
	}
	there := func(branch string) string { return git("ls-remote", remote, "refs/heads/"+branch) }

	b := a.Branch()
	if b.Name != "main" || !b.New || b.Ahead != 1 || b.Commits[0] != "x" || there("main") != "" {
		t.Fatalf("first: %+v", b)
	}
	if err := a.Push(dir, b); err != nil {
		t.Fatal(err)
	}
	if b = a.Branch(); b.New || b.Ahead != 0 || !strings.HasPrefix(there("main"), b.Head) || git("config", "branch.main.merge") != "refs/heads/main" {
		t.Errorf("after the first push: %+v", b)
	}

	// Started from origin/main, so it follows main: it must go to its own name.
	git("checkout", "-q", "-b", "feat/x", "--track", "origin/main")
	main := there("main")
	commit("b.txt")
	if b = a.Branch(); b.Name != "feat/x" || !b.New || b.Ahead != 1 {
		t.Fatalf("branch: %+v", b)
	}
	commit("c.txt")
	if a.Push(dir, b) == nil || a.Push("/", a.Branch()) == nil || there("feat/x") != "" {
		t.Error("sent what was not on screen")
	}
	if err := a.Push(dir, a.Branch()); err != nil {
		t.Fatal(err)
	}
	if there("main") != main || there("feat/x") == "" {
		t.Error("a branch must go to the one with its name")
	}

	// Someone else sent a commit meanwhile: refused, never forced.
	git("reset", "-q", "--hard", "HEAD~1")
	commit("d.txt")
	other := there("feat/x")
	if b = a.Branch(); b.Ahead != 1 || b.Behind != 1 {
		t.Errorf("both ways: %+v", b)
	}
	if err := a.Push(dir, b); err == nil || !strings.Contains(err.Error(), "Verifique de novo") || there("feat/x") != other {
		t.Errorf("must be refused: %v", err)
	}
	git("checkout", "-q", "--detach")
	if b = a.Branch(); b.Name != "" {
		t.Errorf("no branch: %+v", b)
	}
}

func TestRequestPage(t *testing.T) {
	for _, c := range [][3]string{
		{"git@github.com:o/r.git", "feat/x #1", "https://github.com/o/r/compare/feat/x%20%231?expand=1"},
		{"https://user:segredo@github.com/o/r.git", "b", "https://github.com/o/r/compare/b?expand=1"},
		{"ssh://git@github.com:22/o/r", "b", "https://github.com/o/r/compare/b?expand=1"},
		{"git@gitlab.com:g/s/r.git", "b", "https://gitlab.com/g/s/r/-/merge_requests/new?merge_request%5Bsource_branch%5D=b"},
		{"git@bitbucket.org:o/r.git", "a&b", "https://bitbucket.org/o/r/pull-requests/new?source=a%26b"},
		{"/srv/git/r.git", "b", ""}, {"git@github-work:o/r.git", "b", ""}, {"file:///srv/r.git", "b", ""}, {"", "b", ""},
	} {
		if got := requestPage(c[0], c[1]); got != c[2] {
			t.Errorf("%s: %s, want %s", c[0], got, c[2])
		}
	}
}
