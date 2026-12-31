package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestTree(t *testing.T) {
	t.Setenv("CLAUDE_AGENTS_DIR", t.TempDir())
	dir, outside := t.TempDir(), t.TempDir()
	if out, err := exec.Command("git", "-C", dir, "init").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	os.WriteFile(filepath.Join(dir, ".gitignore"), []byte("node_modules/\n.env\nbuild/\n"), 0o600)
	os.MkdirAll(filepath.Join(dir, "web/node_modules/empty"), 0o700)
	os.WriteFile(filepath.Join(outside, "x"), []byte("x"), 0o600)
	os.Symlink(outside, filepath.Join(dir, "out"))
	a := &App{project: dir}
	ok := func(err error) {
		t.Helper()
		if err != nil {
			t.Error(err)
		}
	}
	refused := func(what string, err error) {
		t.Helper()
		if err == nil {
			t.Error("must be refused: " + what)
		}
	}
	read := func(name string) string { b, _ := os.ReadFile(filepath.Join(dir, name)); return string(b) }

	ok(a.Create(dir, "src/app/main.ts", false))
	ok(a.Create(dir, ".env", false))
	ok(a.Create(dir, "src/empty", true))
	if got := a.Folders(); !slices.Equal(got, []string{"src/empty/"}) {
		t.Errorf("folders: %q", got)
	}
	if got := a.Files(); !slices.Contains(got, ".env") || !slices.Contains(got, "src/app/main.ts") {
		t.Errorf("files: %q", got)
	}
	os.WriteFile(filepath.Join(dir, "src/app/main.ts"), []byte("a"), 0o600)
	for _, name := range []string{"", ".", "../x", "/tmp/x", "a/../b", "a//b", "a/", ".git/hooks/x", "a/.GIT/x", "server.key", "src/app/main.ts", "build", "node_modules/x", "out/new", "a\nb"} {
		refused("create "+name, a.Create(dir, name, name == "build"))
		if name != "build" { // ignored only as a folder
			refused("rename to "+name, a.Rename(dir, "src/app/main.ts", name))
		}
	}
	for _, name := range []string{"", ".", "..", ".git", "out/x", "none"} {
		refused("remove "+name, a.Remove(dir, name))
	}
	refused("into itself", a.Rename(dir, "src", "src/app/src"))
	refused("another project", a.Remove(outside, "x"))
	if read("src/app/main.ts") != "a" {
		t.Error("a refused change changed the file")
	}

	ok(a.Rename(dir, "src/app/main.ts", "src/app/Main.ts"))
	ok(a.Rename(dir, "src", "lib"))
	if read("lib/app/Main.ts") != "a" {
		t.Error("the folder did not move with its files")
	}
	ok(a.Remove(dir, "lib"))
	ok(a.Remove(dir, "out")) // the link, not what it leads to
	if _, err := os.Stat(filepath.Join(outside, "x")); err != nil {
		t.Error("removing a link removed what it leads to")
	}
	if _, err := os.Lstat(filepath.Join(dir, "lib")); err == nil {
		t.Error("not removed")
	}
	if kept, _ := filepath.Glob(filepath.Join(discardedDir(), "*/lib/app/Main.ts")); len(kept) != 1 {
		t.Errorf("no copy: %q", kept)
	}
}
