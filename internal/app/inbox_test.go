package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestInbox(t *testing.T) {
	home, bin, one, two := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_AGENTS_DIR", filepath.Join(home, "cfg"))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	fake := `#!/bin/sh
[ "$1" = agents ] && { echo '[]'; exit; }
pwd >> "$HOME/dirs"
while read -r line; do case "$line" in
*'"type":"user"'*) echo '{"type":"assistant","message":{"content":[{"type":"text","text":"O **contexto**."}]}}'
echo '{"type":"assistant","parent_tool_use_id":"x","message":{"content":[{"type":"text","text":"de um agente"}]}}'
echo '{"type":"control_request","request_id":"r1","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":"ls"}}}';;
*control_response*) echo '{"type":"result","subtype":"success","result":"Pronto. Publico?"}';;
*crash*) echo 'boom' >&2; exit 3;;
esac; done
`
	os.WriteFile(filepath.Join(bin, "claude"), []byte(fake), 0o700)
	a := &App{project: one, procs: map[string]*proc{}, outside: map[string]external{}, errs: map[string]string{}}
	const sid = "51111111-2222-3333-4444-555555555555"
	t.Cleanup(func() { a.releaseIdle(); time.Sleep(300 * time.Millisecond) })
	first := func() InboxItem {
		if in := a.Inbox(); len(in) == 1 {
			return in[0]
		}
		return InboxItem{}
	}
	if err := a.Send(sid, "oi"); err != nil {
		t.Fatal(err)
	}
	if err := a.Enqueue(sid, "depois"); err != nil {
		t.Fatal(err)
	}
	if err := a.setProject(two); err != nil {
		t.Fatal(err)
	}
	eventually(t, "decision", func() bool { return first().Request != nil })
	if g := first(); g.Project != one || g.Who != "Claude" || !strings.Contains(g.HTML, "<strong>contexto</strong>") || g.News {
		t.Errorf("a decision comes with what the PM said before it: %+v", g)
	}

	a.Answer(sid, "r1", true, nil)
	eventually(t, "answer", func() bool { return first().News })
	if g := first(); g.Request != nil || g.Text != "Pronto. Publico?" || g.Held == "" || g.Queued != 1 {
		t.Errorf("an answer with a stopped queue is one item: %+v", g)
	}
	if n := a.Projects("")[1]; n.Dir != one || n.Count != 1 {
		t.Errorf("count: %+v", n)
	}
	a.Seen(sid)
	if g := first(); g.News || g.Held == "" {
		t.Errorf("a stopped queue stays after the answer is seen: %+v", g)
	}

	a.controlPM(sid, map[string]any{"subtype": "crash"})
	eventually(t, "crash", func() bool { g := first(); return g.Failed && strings.Contains(g.Text, "boom") })
	if err := a.Reply(sid, one, "de novo"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "second decision", func() bool { return first().Request != nil })
	if b, _ := os.ReadFile(filepath.Join(home, "dirs")); string(b) != one+"\n"+one+"\n" {
		t.Errorf("a reply must start the PM in its project: %q", b)
	}

	// The queue goes on in its project too, with the PM gone and another project on screen.
	a.controlPM(sid, map[string]any{"subtype": "crash"})
	eventually(t, "second crash", func() bool { return first().Failed })
	if err := a.SendQueued(sid); err != nil {
		t.Fatal(err)
	}
	eventually(t, "third start", func() bool {
		b, _ := os.ReadFile(filepath.Join(home, "dirs"))
		return string(b) == strings.Repeat(one+"\n", 3)
	})
	eventually(t, "third decision", func() bool { return first().Request != nil })
	a.Answer(sid, "r1", true, nil)
	eventually(t, "end", func() bool { return !a.State(sid).Busy })
}
