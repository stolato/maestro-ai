package app

import (
	"fmt"
	"os/exec"
	"strings"
	"testing"
)

func TestBlame(t *testing.T) {
	dir, git, write := hostile(t)
	write("a b.go", "um\ndois\ntres\n")
	write(".env", "A=1\n")
	git("add", "-Af")
	git("-c", "user.name=Ana", "commit", "-qm", "primeiro")
	write("a b.go", "um\n\tdois\nauthor falso\nsummary falso\n")
	git("commit", "-qam", "segundo: com dois pontos")
	b, _ := exec.Command("git", "-C", dir, "rev-parse", "HEAD").Output()
	head := strings.TrimSpace(string(b))
	write("a b.go", "nada disso\n")
	a := &App{project: dir}
	got, err := a.Blame(dir, head, "a b.go")
	text := ""
	for _, n := range got.Lines {
		text += fmt.Sprintf("%s/%s ", got.Commits[n].Author, got.Commits[n].Subject)
	}
	// The second line only got a tab: it is still of who wrote it.
	if want := "Ana/primeiro Ana/primeiro a/segundo: com dois pontos a/segundo: com dois pontos "; err != nil || text != want || got.Commits[0].At == 0 {
		t.Errorf("%v, got %q", err, text)
	}
	for _, name := range []string{".env", "../x", "nao-existe"} {
		if _, err := a.Blame(dir, head, name); err == nil {
			t.Error("answered for", name)
		}
	}
	if _, err := a.Blame(dir, "--output=x", "a b.go"); err == nil {
		t.Error("took an option as a commit")
	}
}
