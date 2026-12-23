package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestDiffLines(t *testing.T) {
	dir := t.TempDir()
	write := func(name, text string) { os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600) }
	git := func(args ...string) {
		if out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput(); err != nil {
			t.Fatal(string(out))
		}
	}
	middle := strings.Repeat("linha\n", 20)
	git("init")
	write("a.go", "package a\n\n/*\n"+middle+"velho\n*/\nfunc f() string { return \"x\" }\n")
	write("dos.go", "package a\r\nvar a = 1\r\n")
	write("notas.zzz", "um\n")
	git("add", ".")
	git("commit", "-m", "x")
	write("a.go", "package a\n\n/*\n"+middle+"novo return\n*/\nfunc f() string { return \"<b>\" }\n")
	write("dos.go", "package a\r\nvar a = 2\r\n")
	write("notas.zzz", "dois\n")
	write("novo.sql", "SELECT 'a' FROM t -- fim\n")
	a := &App{project: dir}
	class := func(file, kind, text string) string {
		lines, err := a.DiffLines(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range lines {
			for _, p := range l.Parts {
				if l.Kind == kind && strings.Contains(p.Text, text) {
					return p.Class
				}
			}
		}
		return "not found"
	}
	for _, c := range []struct{ file, kind, text, want string }{
		{"a.go", "add", "novo return", "t-com"}, // the comment starts above the hunk
		{"a.go", "del", "velho", "t-com"},
		{"a.go", "add", "func", "t-key"},
		{"a.go", "add", "<b>", "t-str"},
		{"a.go", "del", `"x"`, "t-str"},
		{"dos.go", "add", "2", "t-num"},
		{"novo.sql", "add", "SELECT", "t-key"},
		{"novo.sql", "add", "fim", "t-com"},
		{"notas.zzz", "add", "dois", ""},
	} {
		if got := class(c.file, c.kind, c.text); got != c.want {
			t.Errorf("%s %s %q: %q, want %q", c.file, c.kind, c.text, got, c.want)
		}
	}

	// Each line knows its number in the version it is in.
	numbered, _ := a.DiffLines("a.go")
	for _, l := range numbered {
		if want := map[string]int{"velho": 24, "novo return": 24, "*/": 25}[joined(l.Parts)]; want != 0 && l.Line != want {
			t.Errorf("%q: line %d, want %d", joined(l.Parts), l.Line, want)
		}
	}

	// Colors must never change what the diff says.
	for _, file := range []string{"a.go", "novo.sql", "notas.zzz"} {
		diff, _ := a.FileDiff(file)
		lines, _ := a.DiffLines(file)
		var text []string
		for _, l := range lines {
			text = append(text, joined(l.Parts))
		}
		want := strings.TrimSuffix(diff[strings.Index(diff, "@@"):], "\n")
		want = regexp.MustCompile(`(?m)^[ +-]`).ReplaceAllString(want, "") // the kind of the line tells it
		if strings.Join(text, "\n") != want {
			t.Errorf("%s:\n%s\nwant\n%s", file, strings.Join(text, "\n"), want)
		}
	}

	// A file that changed after the diff was made stays without colors.
	if l := diffLines("@@ -1 +1 @@\n+var a = 1\n", nil, colors("a.go", []byte("var b = 2\n"))); len(l) != 2 || len(l[1].Parts) != 1 || l[1].Parts[0].Class != "" {
		t.Errorf("%+v", l)
	}
	if l, _ := a.DiffLines("../x"); len(l) != 0 {
		t.Errorf("outside the project: %+v", l)
	}
}
