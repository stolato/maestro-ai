package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A PM belongs to its project, whatever is on screen, and the menu tells when it needs the user or has answered.
func TestPMKeepsItsProject(t *testing.T) {
	home, bin, one, two := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_AGENTS_DIR", filepath.Join(home, "cfg"))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	fake := strings.Replace(fakeClaude, "while read", "pwd >> \"$HOME/dirs\"\nwhile read", 1)
	os.WriteFile(filepath.Join(bin, "claude"), []byte(fake), 0o700)
	window := func(project string) *App {
		a := &App{project: project, procs: map[string]*proc{}, outside: map[string]external{}, errs: map[string]string{}}
		a.attach()
		return a
	}
	const sid = "31111111-2222-3333-4444-555555555555"
	status := func(a *App, dir, onScreen string) string {
		for _, p := range a.Projects(onScreen) {
			if p.Dir == dir {
				return p.Status + " " + p.SID
			}
		}
		return "not listed"
	}

	first := window(one)
	if err := first.Send(sid, "oi"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { first.releaseIdle(); time.Sleep(300 * time.Millisecond) })
	if err := first.setProject(two); err != nil {
		t.Fatal(err)
	}
	eventually(t, "waiting", func() bool { return status(first, one, "") == "waiting "+sid })
	if got := status(first, two, ""); got != " " {
		t.Errorf("the other project has nothing going on: %q", got)
	}

	second := window(two)
	if got := second.procs[sid].project; got != one {
		t.Errorf("after opening the app again the PM is in %q, want %q", got, one)
	}

	first.Answer(sid, "r1", true, nil)
	eventually(t, "news", func() bool { return status(first, one, "") == "news "+sid })
	if got := status(first, one, sid); got != " " {
		t.Errorf("an answer on screen is not news: %q", got)
	}

	// Started again with the other project on screen: still in its own.
	first.mu.Lock()
	first.procs[sid].stale = true
	first.mu.Unlock()
	if err := first.Send(sid, "oi"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "second start", func() bool {
		b, _ := os.ReadFile(filepath.Join(home, "dirs"))
		return strings.Count(string(b), "\n") == 2
	})
	if b, _ := os.ReadFile(filepath.Join(home, "dirs")); string(b) != one+"\n"+one+"\n" {
		t.Errorf("ran in %q", b)
	}
	eventually(t, "second request", func() bool { return len(first.State(sid).Pending) == 1 })
	first.Answer(sid, "r1", true, nil)
	eventually(t, "end of turn", func() bool { return !first.State(sid).Busy })

	if err := first.OpenProject(one); err != nil || first.Project() != one {
		t.Errorf("a recent project must open: %v", err)
	}
	if first.OpenProject("/etc") == nil {
		t.Error("only projects chosen by the user can be opened")
	}
}
