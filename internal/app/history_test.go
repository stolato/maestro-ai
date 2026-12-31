package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestHistory(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Ana", "-c", "user.email=a@b", "-c", "commit.gpgsign=false"}, args...)...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, text string) { os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600) }
	a := &App{project: dir}
	run("init", "-b", "main")
	if h, err := a.History(dir, HistoryQuery{Limit: 5}); err != nil || len(h.Commits) != 0 {
		t.Fatalf("empty: %v %v", h, err)
	}
	write("a b.go", "package a\n")
	write(".env", "SENHA=1\n")
	run("add", "-A")
	run("commit", "-m", "Primeiro")
	run("tag", "v1")
	run("update-ref", "refs/remotes/origin/main", "HEAD")
	run("switch", "-c", "lado")
	write("lado.txt", "x\n")
	run("add", "-A")
	run("commit", "-m", "No lado\n\nCorpo da mensagem.\n\nFim.")
	run("switch", "main")
	write("a b.go", "package a\n\nvar x = 1\n")
	run("commit", "-am", "Muda o Go")
	list := func(q HistoryQuery) string {
		t.Helper()
		h, err := a.History(dir, q)
		if err != nil {
			t.Fatal(err)
		}
		var s []string
		for _, c := range h.Commits {
			s = append(s, c.Subject)
		}
		return strings.Join(s, "|")
	}
	if got := list(HistoryQuery{Limit: 9}); got != "Muda o Go|Primeiro" {
		t.Error("this branch:", got)
	}
	if got := list(HistoryQuery{All: true, Limit: 9}); strings.Count(got, "|") != 2 || !strings.HasSuffix(got, "|Primeiro") {
		t.Error("all:", got)
	}
	run("merge", "--no-ff", "-m", "Junta", "lado")
	h, _ := a.History(dir, HistoryQuery{Limit: 1})
	if top := h.Commits[0]; !h.More || len(top.Parents) != 2 || !top.Unsent || len(top.Refs) != 1 || top.Refs[0] != (Ref{"main", "head"}) || top.Author != "Ana" {
		t.Errorf("top: %+v", h)
	}
	merge, _ := a.ShowCommit(dir, h.Commits[0].Hash)
	if len(merge.Files) != 1 || merge.Files[0].Path != "lado.txt" {
		t.Errorf("merge: %+v", merge.Files)
	}
	if got := list(HistoryQuery{Text: "ANA", Limit: 9}); strings.Count(got, "|") != 3 {
		t.Error("author:", got)
	}
	if got := list(HistoryQuery{Text: "lado", All: true, Limit: 9}); got != "No lado" {
		t.Error("text:", got)
	}
	if got := list(HistoryQuery{Text: "nada disso", Limit: 9}); got != "" {
		t.Error("no match:", got)
	}
	if got := list(HistoryQuery{Path: "a b.go", Limit: 9}); got != "Muda o Go|Primeiro" {
		t.Error("file:", got)
	}
	side, err := a.ShowCommit(dir, run("rev-parse", "lado"))
	if err != nil || side.Subject != "No lado" || side.Message != "Corpo da mensagem.\n\nFim." || side.Files[0].Status != "new" || side.Files[0].Added != 1 {
		t.Errorf("commit: %+v %v", side, err)
	}
	root := run("rev-parse", "v1")
	first, err := a.ShowCommit(dir, root)
	if err != nil || len(first.Files) != 2 || first.Unsent || len(first.Refs) != 2 {
		t.Errorf("root: %+v %v", first, err)
	}
	lines, err := a.CommitDiff(dir, run("rev-parse", "main^"), "a b.go")
	if err != nil || len(lines) != 4 || lines[3].Kind != "add" || lines[3].Line != 3 || len(lines[3].Parts) < 2 {
		t.Errorf("diff: %+v %v", lines, err)
	}
	if _, err := a.CommitDiff(dir, root, ".env"); err == nil {
		t.Error("a file of passwords was shown")
	}
	if _, err := a.ShowCommit(dir, "--output=/tmp/x"); err == nil {
		t.Error("an option was taken as a commit")
	}
}
