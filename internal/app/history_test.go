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

func TestCommitActions(t *testing.T) {
	dir := t.TempDir()
	for k, v := range map[string]string{"GIT_AUTHOR_NAME": "Ana", "GIT_AUTHOR_EMAIL": "a@b", "GIT_COMMITTER_NAME": "Ana", "GIT_COMMITTER_EMAIL": "a@b", "GIT_CONFIG_GLOBAL": "/dev/null"} {
		t.Setenv(k, v)
	}
	run := func(args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(name, text string) { os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600) }
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }
	commit := func(message string) string {
		run("add", "-A")
		run("commit", "-m", message)
		return run("rev-parse", "HEAD")
	}
	a := &App{project: dir, procs: map[string]*proc{}}
	run("init", "-b", "main")
	write("a", "1\n")
	write("b", "1\n")
	first := commit("um")
	write("a", "2\n")
	second := commit("dois")
	write("b", "não commitado\n")

	if err := a.Revert(dir, second); err != nil || read("a") != "1\n" || read("b") != "não commitado\n" || !strings.Contains(run("log", "-1", "--format=%s"), "dois") {
		t.Fatalf("revert: %v, a=%q b=%q", err, read("a"), read("b"))
	}
	head := run("rev-parse", "HEAD")
	stays := func(what string, err error) {
		t.Helper()
		if err == nil || run("rev-parse", "HEAD") != head || read("a") != "1\n" || read("b") != "não commitado\n" || run("status", "--porcelain") != "M b" || started(dir, "REVERT_HEAD") {
			t.Errorf("%s: %v, a=%q b=%q %s", what, err, read("a"), read("b"), run("status"))
		}
	}
	stays("already undone", a.Revert(dir, second))
	stays("a file not committed", a.Revert(dir, first))
	run("commit", "-am", "b")
	write("a", "3\n")
	commit("tres")
	write("a", "4\n")
	commit("quatro")
	write("b", "de novo\n")
	head = run("rev-parse", "HEAD")
	if err := a.Revert(dir, run("rev-parse", "HEAD~1")); err == nil || read("a") != "4\n" || read("b") != "de novo\n" || run("status", "--porcelain") != "M b" || run("rev-parse", "HEAD") != head {
		t.Errorf("conflict: %v, a=%q b=%q %s", err, read("a"), read("b"), run("status"))
	}
	a.procs["x"] = &proc{sid: "x", busy: true, project: dir}
	if a.Revert(dir, head) == nil || a.BranchAt(dir, "nova", first) == nil {
		t.Error("changed the files under someone at work")
	}
	a.procs = map[string]*proc{}
	if err := a.BranchAt(dir, "nova", first); err == nil || run("branch", "--show-current") != "main" {
		t.Error("a file not committed was overwritten:", err)
	}
	run("checkout", "b")
	if err := a.BranchAt(dir, "nova", first); err != nil || run("branch", "--show-current") != "nova" || run("rev-parse", "HEAD") != first {
		t.Error("branch:", err)
	}
	if a.Revert(dir, head) == nil {
		t.Error("undid a commit of another branch")
	}
	run("switch", "main")
	run("switch", "-c", "lado", first)
	write("c", "1\n")
	commit("c")
	run("switch", "main")
	run("merge", "--no-ff", "-m", "junta", "lado")
	merge := run("rev-parse", "HEAD")
	if err := a.Revert(dir, merge); err != nil || read("c") != "" {
		t.Error("merge:", err)
	}
	run("remote", "add", "origin", "https://ana:senha@github.com/o/r.git")
	if v, _ := a.ShowCommit(dir, merge); v.Page != "" || !v.Here {
		t.Errorf("not sent: %q %v", v.Page, v.Here)
	}
	run("update-ref", "refs/remotes/origin/main", "main")
	if v, _ := a.ShowCommit(dir, merge); v.Page != "https://github.com/o/r/commit/"+merge {
		t.Errorf("page: %q", v.Page)
	}
}
