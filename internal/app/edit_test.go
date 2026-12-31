package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

func TestEditFile(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string, mode os.FileMode) {
		f := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(f), 0o700)
		os.WriteFile(f, []byte(text), mode)
		os.Chmod(f, mode)
	}
	write(".gitignore", ".env*\nnode_modules\nignored\n", 0o600)
	write(".env", "URL=a\n", 0o640)
	write("web/.env.local", "URL=b\n", 0o600)
	write("node_modules/x/.env", "NO", 0o600)
	write("src/environments/environment.ts", "url: 'a'\r\nb\r\n", 0o755)
	write("mixed", "a\r\nb\n", 0o600)
	write("latin", "a\xe7", 0o600)
	write("readonly", "a", 0o400)
	write("ignored", "a", 0o600)
	write("server.key", "a", 0o600)
	os.Symlink(".env", filepath.Join(dir, "link"))
	if out, err := exec.Command("git", "-C", dir, "init").CombinedOutput(); err != nil {
		t.Fatal(string(out))
	}
	a := &App{project: dir}

	files := a.Files()
	if !slices.Contains(files, ".env") || !slices.Contains(files, "web/.env.local") || slices.Contains(files, "node_modules/x/.env") || slices.Contains(files, "ignored") {
		t.Errorf("list: %q", files)
	}
	if v, err := a.ReadFile(".env", 0); err != nil || !v.Hidden || v.Lines != nil {
		t.Errorf("an .env must come without its text: %+v %v", v, err)
	}
	for _, c := range []struct {
		name, text, want string
		mode             os.FileMode
	}{{".env", "URL=c\n", "URL=c\n", 0o640}, {"src/environments/environment.ts", "url: 'c'\nb\n", "url: 'c'\r\nb\r\n", 0o755}} {
		before, err := a.EditFile(dir, c.name)
		if err != nil {
			t.Fatal(err)
		}
		if err := a.SaveFile(dir, c.name, before, c.text); err != nil {
			t.Fatal(err)
		}
		f := filepath.Join(dir, c.name)
		b, _ := os.ReadFile(f)
		if st, _ := os.Stat(f); string(b) != c.want || st.Mode().Perm() != c.mode {
			t.Errorf("%s: %q %v", c.name, b, st.Mode())
		}
		if err := a.SaveFile(dir, c.name, before, "lost"); err == nil {
			t.Errorf("%s: saved over a change made by someone else", c.name)
		}
		if b, _ := os.ReadFile(f); string(b) != c.want {
			t.Errorf("%s: a refused save wrote %q", c.name, b)
		}
	}
	if got := a.Colors(".env", "# x\nURL='a'\n\n"); len(got) != 3 || got[0][0].Class != "t-com" || joined(got[1]) != "URL='a'" || got[1][len(got[1])-1].Class != "t-str" {
		t.Errorf("colors: %+v", got)
	}
	for _, name := range []string{"mixed", "latin", "ignored", "server.key", "link", "../x", "src", ".git/config"} {
		if _, err := a.EditFile(dir, name); err == nil {
			t.Errorf("%s must not be editable", name)
		}
	}
	if err := a.SaveFile(dir, "readonly", "a", "b"); err == nil {
		t.Error("saved a read-only file")
	}
	if err := a.SaveFile(t.TempDir(), ".env", "URL=c\n", "b"); err == nil {
		t.Error("saved in a project that is not open")
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}
}
