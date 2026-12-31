package app

import (
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The attacks of the security review, kept so that none of them works again.

func hostile(t *testing.T) (dir string, git func(...string), write func(name, text string)) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CLAUDE_AGENTS_DIR", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	dir = t.TempDir()
	git = func(args ...string) {
		t.Helper()
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=a", "-c", "user.email=a@b"}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s", args, out)
		}
	}
	write = func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	git("init", "-q", "-b", "main")
	return dir, git, write
}

func TestFolderNotTrusted(t *testing.T) {
	dir, git, write := hostile(t)
	ran := filepath.Join(t.TempDir(), "ran")
	write("a", "1")
	git("add", "-A")
	git("commit", "-qm", "um")
	git("config", "core.fsmonitor", "echo x >> "+ran)
	mine := t.TempDir()
	a := &App{project: mine, procs: map[string]*proc{}, outside: map[string]external{}}
	asked := 0
	answer := func(yes bool) func() bool { return func() bool { asked++; return yes } }
	if got, err := a.admit(dir, answer(false)); err != nil || got != mine || a.Project() != mine || asked != 1 {
		t.Errorf("refused: %q %v, project %q, asked %d", got, err, a.Project(), asked)
	}
	if a.OpenProject(dir) == nil {
		t.Error("opened without asking")
	}
	if _, err := os.Stat(ran); err == nil {
		t.Error("a command of the folder ran before the answer")
	}
	if got, _ := a.admit(dir, answer(true)); got != dir || a.Project() != dir || asked != 2 {
		t.Errorf("accepted: %q, asked %d", got, asked)
	}
	a.admit(mine, answer(false))
	if got, _ := a.admit(dir, answer(false)); got != dir || asked != 2 {
		t.Errorf("a folder already used was asked about again: %q, asked %d", got, asked)
	}
}

func TestSecretsStayHere(t *testing.T) {
	dir, git, write := hostile(t)
	bin := t.TempDir()
	sent := filepath.Join(bin, "sent")
	os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\ncat > '"+sent+"'\necho ok\n"), 0o700)
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	write(".env", "A=1\n")
	write("server.pem", "1\n")
	git("add", "-Af")
	git("commit", "-qm", "um")
	names := []string{".env", "server.pem", "id_rsa", ".env.local"}
	for _, n := range names {
		write(n, "A=SEGREDO\n")
	}
	write("a.go", "package visivel\n")
	a := &App{project: dir, procs: map[string]*proc{}}
	if _, err := a.SuggestMessage(dir, a.Changes()); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(sent)
	if text := string(b); strings.Contains(text, "SEGREDO") || !strings.Contains(text, "visivel") || !strings.Contains(text, "id_rsa") {
		t.Errorf("sent to the model: %s", text)
	}
	for _, n := range names {
		if lines, err := a.DiffLines(n); err == nil {
			t.Errorf("%s on the screen: %v", n, lines)
		}
	}
	write("AGENTS.md", "visivel")
	for name, to := range map[string]string{"NOTAS.md": ".env", "x.md": "id_rsa", "c.md": ".git/config", "CLAUDE.md": "AGENTS.md"} {
		os.Symlink(to, filepath.Join(dir, name))
		if html, err := a.ReadDoc(name); (err == nil) != (to == "AGENTS.md") {
			t.Errorf("%s -> %s: %q %v", name, to, html, err)
		}
	}
	write(".env", "A=SEGREDO\nKEY=\"-----BEGIN\nSEGREDOxyz==\nfim SEGREDO=\"\nB=SEGREDO\n")
	hits, _ := a.SearchText(dir, "SEGREDO", true)
	if text := fmt.Sprint(hits); strings.Contains(text, "SEGREDO") || !strings.Contains(text, "5 B=••••") || strings.Count(text, "escondida") != 2 {
		t.Errorf("found: %v", hits)
	}
}

func TestNothingOutsideTheProject(t *testing.T) {
	dir, _, _ := hostile(t)
	out := t.TempDir()
	for _, n := range []string{"x.png", "x.txt", "x.md"} {
		os.WriteFile(filepath.Join(out, n), []byte("FORA"), 0o600)
		os.Symlink(filepath.Join(out, n), filepath.Join(dir, n))
	}
	os.Symlink(out, filepath.Join(dir, "pasta"))
	a := &App{project: dir, procs: map[string]*proc{}}
	for _, u := range []string{"/project/x.png", "/project/pasta/x.png", "/project/../x.png", "/project/%2e%2e/x.png", "/attachment/../../x.png"} {
		r := httptest.NewRecorder()
		a.ServeHTTP(r, httptest.NewRequest("GET", "http://wails"+u, nil))
		if r.Code != 404 {
			t.Error("served", u)
		}
	}
	_, edit := a.EditFile(dir, "x.txt")
	_, save := a.SaveFile(dir, "pasta/x.txt", "FORA", "X")
	_, doc := a.ReadDoc("pasta/x.md")
	for what, err := range map[string]error{"edit": edit, "save": save, "doc": doc, "create": a.Create(dir, "pasta/novo.txt", false),
		"remove": a.Remove(dir, "pasta/x.txt"), "git": a.Create(dir, ".GIT/hooks/x", false)} {
		if err == nil {
			t.Error("allowed:", what)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(out, "x.txt")); string(b) != "FORA" {
		t.Error("changed a file outside")
	}
}

func TestHostileMarkdown(t *testing.T) {
	dir, _, write := hostile(t)
	write("m.md", "<script>x</script>\n\n<img src=x onerror=x>\n\n[a](javascript:x) [b](JaVaScRiPt:x) [c](&#106;avascript:x) [d](data:text/html,x) [e](file:///etc/passwd) [f](vbscript:x)\n\n![g](x\"onerror=\"x)\n\n<svg onload=x>\n")
	html, err := (&App{project: dir}).ReadDoc("m.md")
	low := strings.ToLower(html)
	for _, bad := range []string{"<script", "<svg", "<img src=x", "href=\"javascript", "href=\"data", "href=\"file", "href=\"vbscript", "\"onerror=\""} {
		if err != nil || strings.Contains(low, bad) {
			t.Errorf("%v %s in %s", err, bad, html)
		}
	}
}
