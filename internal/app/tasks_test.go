package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestTasks(t *testing.T) {
	dir, git, write := hostile(t)
	dir, _ = filepath.EvalSymlinks(dir)
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho '[]'\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	os.MkdirAll(filepath.Join(dir, ".claude/agents"), 0o755)
	write(".gitignore", ".env\n.claude\n")
	write("a", "1")
	a := &App{project: dir, procs: map[string]*proc{}, outside: map[string]external{}}
	if _, err := a.NewTask(dir, "cedo", false); err == nil {
		t.Fatal("made a task without a commit")
	}
	git("config", "user.name", "a")
	git("config", "user.email", "a@b")
	git("add", "-A")
	git("commit", "-qm", "um")
	write(".env", "A=1")
	write(".claude/agents/web.md", "web")
	outside := filepath.Join(t.TempDir(), "x")
	os.WriteFile(outside, []byte("x"), 0o600)
	os.Symlink(outside, filepath.Join(dir, "link.env"))
	write("a", "not committed")
	a.SetCheck(dir, "make test")

	has := func(dir, name string) bool { _, err := os.Lstat(filepath.Join(dir, name)); return err == nil }
	plain, err := a.NewTask(dir, "sem-env", false)
	if err != nil || has(plain, ".env") || !has(plain, ".claude/agents/web.md") {
		t.Fatal("without .env:", err)
	}
	for _, name := range []string{"sem-env", "-x", "a b", "main", "HEAD"} {
		if _, err := a.NewTask(dir, name, false); err == nil {
			t.Error("took the name", name)
		}
	}
	task, err := a.NewTask(dir, "feat/x", true)
	if err != nil || task != dir+"-tarefas/feat-x" || !has(task, ".env") || has(task, "link.env") {
		t.Fatal(task, err)
	}
	if b, _ := os.ReadFile(filepath.Join(task, "a")); string(b) != "1" {
		t.Errorf("it started from %q", b)
	}
	if c, _ := a.CheckState(task); c.Command != "make test" {
		t.Error("the check did not go along")
	}
	parents := map[string]string{}
	for _, p := range a.Projects("") {
		parents[p.Dir] = p.Parent
	}
	if parents[task] != dir || parents[dir] != "" || len(parents) != 3 {
		t.Error(parents)
	}

	// Each one works by itself.
	a.procs["s"] = &proc{sid: "s", project: dir, live: true, busy: true}
	if a.busyIn(task) || !a.busyIn(dir) {
		t.Error("the work of one stops the other")
	}
	if err := a.OpenProject(task); err != nil {
		t.Fatal(err)
	}
	if err := a.SwitchBranch(task, "main", false); err == nil || !strings.Contains(err.Error(), "outra tarefa") {
		t.Error("branch open in two places:", err)
	}

	// It does not end while something would be lost.
	refused := func(what string) {
		t.Helper()
		if _, err := a.EndTask(task); err == nil || !has(task, "a") {
			t.Fatal("ended with", what, err)
		}
	}
	os.WriteFile(filepath.Join(task, "a"), []byte("2"), 0o600)
	refused("a change")
	if out, err := exec.Command("git", "-C", task, "commit", "-qam", "dois").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	os.WriteFile(filepath.Join(task, "novo"), []byte("2"), 0o600)
	refused("a new file")
	os.Remove(filepath.Join(task, "novo"))
	a.KeepDraft(Draft{Dir: task, Path: "a"})
	refused("a draft")
	a.DropDraft(task, "a")
	a.procs["t"] = &proc{sid: "t", project: task, live: true, busy: true}
	refused("someone at work")
	a.procs["t"].busy, a.procs["t"].pending = false, []Request{{ID: "r"}}
	refused("a question")
	delete(a.procs, "t")
	a.queue = map[string][]Queued{"t": {{Project: task}}}
	refused("a queue")
	a.queue = nil
	exec.Command("git", "-C", task, "switch", "-q", "--detach").Run()
	exec.Command("git", "-C", task, "commit", "-q", "--allow-empty", "-m", "solto").Run()
	refused("a commit in no branch")
	exec.Command("git", "-C", task, "switch", "-q", "feat/x").Run()

	// A conversation with nothing to do is ended first.
	cmd := exec.Command("sleep", "60")
	cmd.Start()
	p := &proc{sid: "t", project: task, live: true, pid: cmd.Process.Pid, started: time.Now()}
	a.procs["t"] = p
	go func() { cmd.Wait(); a.mu.Lock(); delete(a.procs, "t"); a.mu.Unlock() }()
	back, err := a.EndTask(task)
	if err != nil || back != dir || a.Project() != dir || has(task, "") || !p.stopped {
		t.Fatal(back, err)
	}
	git("rev-parse", "--verify", "-q", "refs/heads/feat/x") // it has a commit main does not
	if _, err := a.EndTask(plain); err != nil {
		t.Fatal(err)
	}
	if exec.Command("git", "-C", dir, "rev-parse", "--verify", "-q", "refs/heads/sem-env").Run() == nil || has(dir+"-tarefas", "") {
		t.Error("left an empty branch or folder")
	}
	if b, _ := os.ReadFile(filepath.Join(dir, "a")); string(b) != "not committed" || !has(dir, ".env") {
		t.Error("changed the project")
	}
	if _, err := a.EndTask(dir); err == nil {
		t.Error("ended the project itself")
	}
	if len(readTasks()) != 0 {
		t.Error("still listed")
	}
}

func TestTaskOfAFolderInTheRepository(t *testing.T) {
	top, git, _ := hostile(t)
	top, _ = filepath.EvalSymlinks(top)
	dir := filepath.Join(top, "web")
	os.Mkdir(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "a"), []byte("1"), 0o600)
	git("add", "-A")
	git("commit", "-qm", "um")
	a := &App{project: dir}
	if task, err := a.NewTask(dir, "x", false); err != nil || task != top+"-tarefas/x/web" {
		t.Error(task, err)
	}
}

func TestJoinTask(t *testing.T) {
	dir, git, write := hostile(t)
	dir, _ = filepath.EvalSymlinks(dir)
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\necho '[]'\n"), 0o755)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	git("config", "user.name", "a")
	git("config", "user.email", "a@b")
	write("a", "1\n")
	write("b", "1\n")
	git("add", "-A")
	git("commit", "-qm", "um")
	a := &App{project: dir, procs: map[string]*proc{}, outside: map[string]external{}}
	a.SetPrepare(dir, "echo pronto > feito; git add feito; git commit -qm feito")
	task, err := a.NewTask(dir, "x", false)
	if err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(10 * time.Second); a.PrepareState(task).Status == "running" && time.Now().Before(end); {
		time.Sleep(20 * time.Millisecond)
	}
	if c := a.PrepareState(task); c.Status != "ok" {
		t.Fatal("prepare: ", c)
	}
	in := func(dir string, name, text string) {
		t.Helper()
		os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600)
		if out, err := exec.Command("git", "-C", dir, "commit", "-qam", name).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	head := func() string { return gitText(dir, "rev-parse", "HEAD") }
	in(task, "a", "tarefa\n")
	// The project went to another branch, and the one the task came from already has the work.
	git("switch", "-qc", "outra")
	git("branch", "-f", "main", "x")
	if j := a.JoinState(task); j.Into != "outra" || j.From != "main" || !j.InFrom || j.Commits != 2 {
		t.Errorf("another branch: %+v", j)
	}
	git("branch", "-f", "main", "outra")
	git("switch", "-q", "main")
	in(dir, "b", "projeto\n")
	shown := a.JoinState(task)
	if shown != (Join{"main", "x", 2, 1, "main", false, true}) {
		t.Fatal(shown)
	}
	before := head()
	refused := func(what string) {
		t.Helper()
		if _, err := a.JoinTask(task, shown); err == nil || head() != before || gitText(dir, "rev-parse", "-q", "--verify", "MERGE_HEAD") != "" {
			t.Fatal("joined with", what, err)
		}
	}
	if _, err := a.JoinTask(task, Join{"main", "x", 1, 1, "main", false, true}); err == nil {
		t.Error("joined what was not shown")
	}
	a.procs["s"] = &proc{sid: "s", project: dir, busy: true}
	refused("someone at work in the project")
	a.procs["s"].project = task
	refused("someone at work in the task")
	delete(a.procs, "s")
	os.WriteFile(filepath.Join(task, "novo"), nil, 0o600)
	refused("a file left out")
	os.Remove(filepath.Join(task, "novo"))
	write("a", "não commitado\n")
	refused("a change it would overwrite")
	if b, _ := os.ReadFile(filepath.Join(dir, "a")); string(b) != "não commitado\n" {
		t.Fatal("lost a change")
	}
	write("a", "1\n")

	// What is not committed and not touched by the task stays.
	write("b", "em andamento\n")
	if files, err := a.JoinTask(task, shown); err != nil || files != nil {
		t.Fatal(files, err)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "a"))
	c, _ := os.ReadFile(filepath.Join(dir, "b"))
	if string(b) != "tarefa\n" || string(c) != "em andamento\n" || a.JoinState(task).Commits != 0 {
		t.Errorf("%q %q %v", b, c, a.JoinState(task))
	}
	write("b", "projeto\n")

	// A file git ignores here is not written over by one the task brings.
	write(".git/info/exclude", "seg\npasta\n")
	write("seg", "meu")
	write("pasta", "meu")
	for _, name := range []string{"seg", "pasta/x"} {
		os.MkdirAll(filepath.Join(task, "pasta"), 0o755)
		os.WriteFile(filepath.Join(task, name), []byte("da tarefa"), 0o600)
		exec.Command("git", "-C", task, "add", "-f", name).Run()
		in(task, name, "da tarefa")
		shown, before = a.JoinState(task), head()
		refused("an ignored file in the way")
		if name == "seg" {
			git("branch", "traz", "x")
			if err := a.SwitchBranch(dir, "traz", false); err == nil {
				t.Error("changed the branch over an ignored file")
			}
		}
		exec.Command("git", "-C", task, "rm", "-qf", name).Run()
		exec.Command("git", "-C", task, "commit", "-qm", "tira").Run()
	}
	for _, name := range []string{"seg", "pasta"} {
		if b, _ := os.ReadFile(filepath.Join(dir, name)); string(b) != "meu" {
			t.Errorf("%s was lost: %q", name, b)
		}
	}

	in(dir, "a", "projeto\n")
	in(task, "a", "outra\n")
	shown, before = a.JoinState(task), head()
	files, err := a.JoinTask(task, shown)
	if err != nil || len(files) != 1 || files[0] != "a" || head() != before || len(changesIn(dir)) != 0 {
		t.Error("conflict:", files, err)
	}
	if a.JoinState(dir) != (Join{}) {
		t.Error("the project joins itself")
	}
}

func TestNameTask(t *testing.T) {
	dir, git, _ := hostile(t)
	git("commit", "-q", "--allow-empty", "-m", "um")
	git("branch", "cupom-no-checkout")
	bin := t.TempDir()
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	a := &App{project: dir}
	for answer, want := range map[string]string{
		"echo 'Cupom no Checkout'":                          "cupom-no-checkout-2",
		"echo '`x; rm -rf ~`'":                              "x-rm-rf",
		"echo 'Claro! Aqui está um bom nome para a tarefa'": "aceite-cupons-de-10-na-seducao",
		"exit 1": "aceite-cupons-de-10-na-seducao",
	} {
		os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\ncat >/dev/null\n"+answer+"\n"), 0o755)
		if got, err := a.NameTask(dir, "Aceite cupons de 10% na sedução!"); err != nil || got != want {
			t.Errorf("%s: %q %v", answer, got, err)
		}
	}
}
