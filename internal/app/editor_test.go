package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/stolato/maestro-ai/internal/claude"
)

func editorProject(t *testing.T, files map[string]string) (*App, string) {
	t.Setenv("CLAUDE_AGENTS_DIR", t.TempDir())
	dir := t.TempDir()
	for name, text := range files {
		f := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(f), 0o700)
		os.WriteFile(f, []byte(text), 0o700)
	}
	if out, err := exec.Command("git", "-C", dir, "init").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	return &App{project: dir}, dir
}

func TestSearchText(t *testing.T) {
	a, dir := editorProject(t, map[string]string{
		".gitignore": ".env\nignored\n", "a/ação.ts": "x\nconst API_URL = 'é'\n", "b.min.js": strings.Repeat("é", 4000) + "api_url" + strings.Repeat("x", 4000),
		".env": "# api_url antiga: SEGREDO\nexport API_URL=SEGREDO\nOUTRA=\"api_url SEGREDO\"\n", "ignored": "api_url", "k.pem": "api_url", "-e.txt": "api_url [x]*",
	})
	got, err := a.SearchText(dir, "api_url", false)
	if err != nil || got.Cut {
		t.Fatal(got, err)
	}
	list := []string{}
	for _, h := range got.Hits {
		list = append(list, h.Path)
		if strings.Contains(h.Text, "SEGREDO") {
			t.Errorf("a value of the .env was shown: %q", h.Text)
		}
		if len(h.Text) > 320 || (h.Path == "b.min.js" && !strings.Contains(h.Text, "api_url")) {
			t.Errorf("long line: %q", h.Text)
		}
	}
	if want := []string{"-e.txt", ".env", ".env", ".env", "a/ação.ts", "b.min.js"}; !slices.Equal(list, want) {
		t.Errorf("found in %q", list)
	}
	if got, _ := a.SearchText(dir, "API_URL =", true); len(got.Hits) != 1 || got.Hits[0].Line != 2 {
		t.Errorf("exact: %+v", got)
	}
	if got, _ := a.SearchText(dir, "[x]*", false); len(got.Hits) != 1 {
		t.Errorf("not a pattern: %+v", got)
	}
}

func TestDrafts(t *testing.T) {
	a, dir := editorProject(t, nil)
	d := Draft{dir, "a.ts", "a\r\n", "b"}
	if err := a.KeepDraft(d); err != nil {
		t.Fatal(err)
	}
	if err := a.KeepDraft(Draft{dir, "web/.env.local", "", "SEGREDO"}); err == nil {
		t.Error("an .env was copied")
	}
	if got := a.Drafts(dir); !slices.Equal(got, []Draft{d}) {
		t.Errorf("drafts: %+v", got)
	}
	if got := a.Drafts("/other"); len(got) != 0 {
		t.Errorf("of another project: %+v", got)
	}
	if a.DropDraft(dir, "a.ts") != nil || a.DropDraft(dir, "a.ts") != nil || len(a.Drafts(dir)) != 0 {
		t.Error("not dropped")
	}
}

func TestFormat(t *testing.T) {
	a, dir := editorProject(t, map[string]string{
		"node_modules/.bin/prettier":     "#!/bin/sh\necho \"root $2\"; cat\n",
		"web/node_modules/.bin/prettier": "#!/bin/sh\necho 'erro na linha 1' >&2; echo resto >&2; exit 2\n",
	})
	if got, err := a.Format(dir, "a.go", "package a\nfunc  b( ){}\n"); err != nil || got != "package a\n\nfunc b() {}\n" {
		t.Errorf("gofmt: %q %v", got, err)
	}
	if _, err := a.Format(dir, "a.go", "package"); err == nil {
		t.Error("gofmt took a broken file")
	}
	if got, err := a.Format(dir, "src/a.ts", "x"); err != nil || got != "root "+filepath.Join(dir, "src/a.ts")+"\nx" {
		t.Errorf("prettier: %q %v", got, err)
	}
	if _, err := a.Format(dir, "web/src/a.ts", "x"); err == nil || err.Error() != "Prettier: erro na linha 1" {
		t.Errorf("the nearest prettier: %v", err)
	}
	for _, name := range []string{".env", "a.txt", "../a.ts"} {
		if got := a.Formatter(dir, name); got != "" {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestCommitted(t *testing.T) {
	a, dir := editorProject(t, map[string]string{"web/a.ts": "a\n", ".env": "x"})
	if a.Committed(dir, "web/a.ts") != nil {
		t.Error("nothing is committed yet")
	}
	for _, args := range [][]string{{"add", "-f", "."}, {"-c", "user.name=a", "-c", "user.email=a@b", "commit", "-qm", "a"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	os.WriteFile(filepath.Join(dir, "web/a.ts"), []byte("b"), 0o600)
	if got := a.Committed(dir, "web/a.ts"); got == nil || *got != "a\n" {
		t.Errorf("committed: %v", got)
	}
	if a.Committed(dir, ".env") != nil {
		t.Error("the .env was given without being asked")
	}
	if a.Folders() == nil {
		t.Error("a repository must have a list, even if empty")
	}
	if (&App{project: t.TempDir()}).Folders() != nil {
		t.Error("not a repository")
	}
}

func TestSessionStatus(t *testing.T) {
	home, dir := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	files := claude.TranscriptDir(dir)
	os.MkdirAll(files, 0o700)
	a := &App{project: dir, procs: map[string]*proc{
		"asks": {sid: "asks", busy: true, pending: []Request{{}}}, "works": {sid: "works", busy: true}, "idle": {sid: "idle"},
	}, news: map[string]News{"done": {at: time.Now()}}}
	want := map[string]string{"asks": "waiting", "works": "running", "idle": "", "done": "news", "old": ""}
	for sid := range want {
		os.WriteFile(filepath.Join(files, sid+".jsonl"), []byte("{}\n"), 0o600)
	}
	got := a.Sessions()
	if len(got) != len(want) {
		t.Fatalf("got %d conversations", len(got))
	}
	for _, s := range got {
		if s.Status != want[s.ID] {
			t.Errorf("%s: %q, want %q", s.ID, s.Status, want[s.ID])
		}
	}
}
