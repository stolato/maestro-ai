package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFiles(t *testing.T) {
	top := t.TempDir()
	dir := filepath.Join(top, "project")
	for name, text := range map[string]string{
		"project/main.go": "package main\r\n\r\n// olá\r\n", "project/a/ação.txt": "x", "project/.github/ci.yml": "a: 1", "project/empty": "",
		"project/.gitignore": "ignored", "project/ignored": "SECRET", "project/.env": "SECRET", "project/.env.example": "KEY=", "project/a/server.key": "SECRET",
		"project/bin": "a\x00b", "project/big.txt": strings.Repeat("0123456789\n", 60_000), "project/gone.txt": "x", "outside.txt": "SECRET",
	} {
		f := filepath.Join(top, name)
		os.MkdirAll(filepath.Dir(f), 0o700)
		os.WriteFile(f, []byte(text), 0o600)
	}
	os.Symlink(filepath.Join(top, "outside.txt"), filepath.Join(dir, "out"))
	os.Symlink(".env", filepath.Join(dir, "inside"))
	for _, args := range [][]string{{"init"}, {"add", "gone.txt"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	os.Remove(filepath.Join(dir, "gone.txt"))
	a := &App{project: dir}

	want := []string{".env.example", ".github/ci.yml", ".gitignore", "a/ação.txt", "big.txt", "bin", "empty", "inside", "main.go", "out"}
	if got := a.Files(); !slices.Equal(got, want) {
		t.Errorf("list: %q", got)
	}
	v, err := a.ReadFile("main.go", 0)
	if err != nil || len(v.Lines) != 3 || joined(v.Lines[0]) != "package main" || v.Lines[0][0].Class != "t-key" || v.Lines[2][0].Class != "t-com" {
		t.Fatalf("read: %+v %v", v, err)
	}
	if same, err := a.ReadFile("main.go", v.Updated); err != nil || same.Lines != nil {
		t.Errorf("unchanged file read again: %+v %v", same, err)
	}
	if v, err := a.ReadFile("big.txt", 0); err != nil || !v.Cut || joined(v.Lines[len(v.Lines)-1]) != "0123456789" {
		t.Errorf("big file: %v", err)
	}
	if v, err := a.ReadFile("empty", 0); err != nil || v.Lines == nil || len(v.Lines) != 0 {
		t.Errorf("empty file: %+v %v", v, err)
	}
	for _, p := range []string{"../outside.txt", filepath.Join(top, "outside.txt"), "out", "inside", ".env", "a/server.key", "ignored", "bin", "a", ".git/config", "gone.txt", ""} {
		if v, err := a.ReadFile(p, 0); err == nil {
			t.Errorf("%q must be refused, got %+v", p, v)
		}
	}
}
