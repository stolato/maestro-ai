package main

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDocs(t *testing.T) {
	top := t.TempDir()
	dir := filepath.Join(top, "project")
	for name, text := range map[string]string{
		"project/README.md": "# Olá", "project/docs/ux/ação.md": "x", "project/.claude/agents/web.md": "x",
		"project/node_modules/a/README.md": "x", "project/.gitignore": "node_modules", "project/.env": "SECRET",
		"project/docs/a.png": "img", "secret.md": "SECRET", "secret.png": "SECRET",
	} {
		f := filepath.Join(top, name)
		os.MkdirAll(filepath.Dir(f), 0o700)
		os.WriteFile(f, []byte(text), 0o600)
	}
	os.Symlink(filepath.Join(top, "secret.md"), filepath.Join(dir, "link.md"))
	if out, err := exec.Command("git", "init", dir).CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	a := &App{project: dir}

	got := map[string]bool{}
	for _, d := range a.Docs() {
		got[d.Path] = true
	}
	if !got["README.md"] || !got["docs/ux/ação.md"] || got[".claude/agents/web.md"] || got["node_modules/a/README.md"] {
		t.Errorf("list: %v", got)
	}
	if html, err := a.ReadDoc("README.md"); err != nil || !strings.Contains(html, "<h1>Olá</h1>") {
		t.Errorf("read: %q %v", html, err)
	}
	for _, p := range []string{"../secret.md", filepath.Join(top, "secret.md"), "link.md", ".env"} {
		if html, err := a.ReadDoc(p); err == nil {
			t.Errorf("%s must be refused, got %q", p, html)
		}
	}
	for p, want := range map[string]int{"/project/docs/a.png": 200, "/project/.env": 404, "/project/../secret.png": 404, "/project/README.md": 404} {
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/", nil)
		r.URL.Path = p
		a.ServeHTTP(w, r)
		if w.Code != want || strings.Contains(w.Body.String(), "SECRET") {
			t.Errorf("%s: %d, want %d", p, w.Code, want)
		}
	}
}
