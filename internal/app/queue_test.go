package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestHoldAfter(t *testing.T) {
	for _, c := range []struct {
		ok, interrupted bool
		answer          string
		held            bool
	}{{true, false, "Feito.", false}, {true, true, "Feito.", true}, {false, false, "", true}, {true, false, "Feito. **Quer que eu publique?**\n", true}, {true, false, "Era isso? Sim.", false}} {
		if got := holdAfter(c.ok, c.interrupted, c.answer); (got != "") != c.held {
			t.Errorf("%+v: %q", c, got)
		}
	}
}

func TestQueue(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_AGENTS_DIR", filepath.Join(home, "cfg"))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	fake := `#!/bin/sh
[ "$1" = agents ] && { echo '[]'; exit; }
while read -r line; do echo "$line" >> "$HOME/got"; case "$line" in
*pergunta*) echo '{"type":"result","subtype":"success","result":"Qual?"}';;
*demora*) ;;
*'"type":"user"'*) echo '{"type":"result","subtype":"success","result":"ok"}';;
*interrupt*) echo '{"type":"result","subtype":"error_during_execution","is_error":true}';;
esac; done
`
	os.WriteFile(filepath.Join(bin, "claude"), []byte(fake), 0o700)
	os.WriteFile(filepath.Join(bin, "systemd-inhibit"), []byte("#!/bin/sh\nexec sleep 30\n"), 0o700)
	os.WriteFile(filepath.Join(bin, "caffeinate"), []byte("#!/bin/sh\nexec sleep 30\n"), 0o700)
	a := &App{project: home, procs: map[string]*proc{}, outside: map[string]external{}, errs: map[string]string{}}
	const sid = "41111111-2222-3333-4444-555555555555"
	t.Cleanup(func() { a.keepAwake(false); a.releaseIdle(); time.Sleep(300 * time.Millisecond) })
	got := func(text string) bool {
		b, _ := os.ReadFile(filepath.Join(home, "got"))
		return strings.Contains(string(b), text)
	}
	idle := func() bool { return !a.State(sid).Busy }
	later := func() time.Time { return time.Now().Add(time.Minute) }

	if err := a.Send(sid, "demora"); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"um", "pergunta", "tres", "quatro"} {
		if err := a.Enqueue(sid, text); err != nil {
			t.Fatal(err)
		}
	}
	a.watch(later())
	if n := len(a.State(sid).Queue); n != 4 {
		t.Fatalf("nothing goes while the PM works: %d left", n)
	}
	a.Interrupt(sid)
	eventually(t, "interrupted", idle)
	a.watch(later())
	if s := a.State(sid); len(s.Queue) != 4 || s.Held == "" {
		t.Fatalf("an interruption must hold the queue: %+v", s)
	}

	if err := a.SendQueued(sid); err != nil { // the user goes on
		t.Fatal(err)
	}
	eventually(t, "first", func() bool { return got(`"um"`) && idle() })
	a.watch(time.Now())
	if len(a.State(sid).Queue) != 3 {
		t.Error("must wait a little: an agent may wake the PM")
	}
	a.watch(later())
	eventually(t, "second", func() bool { return got(`"pergunta"`) && idle() })
	a.watch(later())
	s := a.State(sid)
	if len(s.Queue) != 2 || s.Held == "" || got(`"tres"`) {
		t.Fatalf("a question must hold the queue: %+v", s)
	}

	if err := a.Unqueue(sid, s.Queue[0].ID); err != nil {
		t.Fatal(err)
	}
	if a.Unqueue(sid, s.Queue[0].ID) == nil {
		t.Error("a message that left the queue cannot be removed")
	}
	b := &App{procs: map[string]*proc{}}
	b.loadQueue()
	if q := b.queue[sid]; len(q) != 1 || q[0].Text != "quatro" || b.held(sid) == "" {
		t.Errorf("after opening the app again the queue is kept, and waits: %+v", b.queue)
	}
	if err := a.Send(sid, "resposta"); err != nil { // the user answers: the queue goes on after it
		t.Fatal(err)
	}
	eventually(t, "answer", func() bool { return got(`"resposta"`) && idle() })
	a.watch(later())
	eventually(t, "last", func() bool { return got(`"quatro"`) && idle() })
	if got(`"tres"`) {
		t.Error("a removed message was sent")
	}
}
