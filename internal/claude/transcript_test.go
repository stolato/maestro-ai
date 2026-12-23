package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReadThread(t *testing.T) {
	f := filepath.Join(t.TempDir(), "s.jsonl")
	full := `{"type":"user","message":{"content":"oi"}}
{"type":"data-flow-records","x":1}
{"type":"assistant","message":{"content":[{"type":"thinking","thinking":""},{"type":"text","text":"olá"},{"type":"tool_use","name":"Bash","input":{"command":"ls"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","content":"x"}]}}
{"type":"user","toolUseResult":{"questions":[{"question":"Prazo?"},{"question":"Onde?"}],"answers":{"Onde?":"Web","Prazo?":"24 h"}},"message":{"content":[{"type":"tool_result","content":"x"}]}}
{"type":"user","toolUseResult":"plain text","message":{"content":[{"type":"tool_result","content":"x"}]}}
{"type":"user","origin":{"kind":"task-notification"},"message":{"content":"<summary>ux terminou</summary>"}}
`
	os.WriteFile(f, []byte(full+`{"type":"assistant","mess`), 0o600)
	th, err := ReadThread(f, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := []Entry{{Role: "user", Text: "oi"}, {Role: "assistant", Text: "olá", HTML: "<p>olá</p>\n"}, {Role: "tool", Text: "Bash: ls"}, {Role: "user", Text: "Prazo?\n→ 24 h\n\nOnde?\n→ Web"}, {Role: "note", Text: "ux terminou"}}
	if len(th.Entries) != len(want) {
		t.Fatalf("got %+v", th.Entries)
	}
	for i := range want {
		if th.Entries[i] != want[i] {
			t.Errorf("entry %d = %+v, want %+v", i, th.Entries[i], want[i])
		}
	}
	if th.Offset != int64(len(full)) {
		t.Errorf("offset %d must stop before the half-written line (%d)", th.Offset, len(full))
	}
}

func TestReadMidTurn(t *testing.T) {
	for _, c := range []struct{ name, attachment, want string }{
		{"text", `"commandMode":"prompt","prompt":" oi "`, "oi"},
		{"blocks", `"commandMode":"prompt","prompt":[{"type":"text","text":"a"},{"type":"image"},{"type":"text","text":"b"}],"origin":{"kind":"human"}`, "a\nb"},
		{"from an agent", `"commandMode":"prompt","prompt":"x","origin":{"kind":"peer"},"isMeta":true`, ""},
		{"notice", `"commandMode":"task-notification","prompt":"x"`, ""},
	} {
		got := parseLine([]byte(`{"attachment":{"type":"queued_command",` + c.attachment + `},"type":"attachment","timestamp":"2026-12-23T01:00:59Z"}`))
		if (c.want == "") != (len(got) == 0) || (len(got) == 1 && got[0] != Entry{Role: "user", Text: c.want, Time: "2026-12-23T01:00:59Z"}) {
			t.Errorf("%s: %+v", c.name, got)
		}
	}
	// Something that only quotes such a record is still a normal message.
	if got := parseLine([]byte(`{"type":"user","message":{"content":"veja \"queued_command\""}}`)); len(got) != 1 {
		t.Errorf("%+v", got)
	}
}

func TestReadCommand(t *testing.T) {
	for _, c := range []struct{ line, role, text string }{
		{`{"type":"user","message":{"content":"<command-name>/model</command-name>\n <command-message>model</command-message>\n <command-args>opus</command-args>"}}`, "user", "/model opus"},
		{`{"type":"user","message":{"content":"<command-message>x</command-message>\n<command-name>/x</command-name>"}}`, "user", "/x"},
		{`{"type":"system","subtype":"local_command","content":"<local-command-stdout>\u001b[1mok\u001b[22m</local-command-stdout>"}`, "assistant", "ok"},
		{`{"type":"user","message":{"content":"<local-command-stderr>falhou</local-command-stderr>"}}`, "assistant", "falhou"},
		{`{"type":"user","message":{"content":"<local-command-stdout>(no content)</local-command-stdout>"}}`, "", ""},
		{`{"type":"system","subtype":"other","content":"\"local_command\""}`, "", ""},
	} {
		got := readLine([]byte(c.line))
		if (c.role == "") != (len(got) == 0) || (len(got) == 1 && (got[0].Role != c.role || got[0].Text != c.text)) {
			t.Errorf("%s: %+v", c.line, got)
		}
	}
}

func TestMarkdownIsSafe(t *testing.T) {
	got := parseLine([]byte(`{"type":"assistant","message":{"content":"| a |\n|---|\n| **b** |\n\n<img src=x onerror=alert(1)>\n\n[x](javascript:alert(1))"}}`))[0].HTML
	if !strings.Contains(got, "<table>") || !strings.Contains(got, "<strong>b</strong>") {
		t.Errorf("markdown not rendered: %s", got)
	}
	if strings.Contains(got, "<img") || strings.Contains(got, "javascript:") {
		t.Errorf("unsafe HTML reached the page: %s", got)
	}
}

func TestAgentStatus(t *testing.T) {
	now := time.Now()
	for _, c := range []struct {
		name, meta string
		log, mt    time.Duration
		alive      time.Duration // 0 = no process
		want       string
	}{
		{"working", `{}`, -1, -60, -90, "running"},
		{"no process", `{}`, -1, -60, 0, "interrupted"},
		{"left over from an older process", `{}`, -100, -100, -90, "interrupted"},
		{"finished", `{"finished":true}`, -1, -1, -90, "done"},
		{"stopped by the user", `{"stoppedByUser":true}`, -1, -1, -90, "stopped"},
		{"finished then resumed", `{"finished":true}`, -1, -30, -90, "running"},
	} {
		dir := t.TempDir()
		base := filepath.Join(dir, "subagents", "agent-x")
		os.MkdirAll(filepath.Dir(base), 0o700)
		os.WriteFile(base+".meta.json", []byte(c.meta), 0o600)
		os.WriteFile(base+".jsonl", nil, 0o600)
		lt, mt := now.Add(c.log*time.Second), now.Add(c.mt*time.Second)
		os.Chtimes(base+".jsonl", lt, lt)
		os.Chtimes(base+".meta.json", mt, mt)
		var since time.Time
		if c.alive != 0 {
			since = now.Add(c.alive * time.Second)
		}
		if got := ListAgents(dir, since); len(got) != 1 || got[0].Status != c.want {
			t.Errorf("%s: got %+v, want %s", c.name, got, c.want)
		}
	}
}

func TestSessionTitle(t *testing.T) {
	dir := t.TempDir()
	write := func(id, body string) { os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(body), 0o600) }
	write("aaaaaaaa-1", `{"type":"user","isMeta":true,"message":{"content":"<local-command-caveat>x"}}
{"type":"user","message":{"content":"<command-name>/clear</command-name>"}}
{"type":"user","message":{"content":[{"type":"text","text":"  uma coisa que precisa revisar na web é a notificação, estou com a web aberta e não"}]}}
`)
	write("bbbbbbbb-2", `{"type":"user","message":{"content":"primeira"}}
{"type":"ai-title","aiTitle":"Título do Claude"}
`)
	write("cccccccc-3", `{"type":"summary"}`)
	got := map[string]string{}
	for _, s := range ListSessions(dir, 20) {
		got[s.ID] = s.Title
	}
	want := map[string]string{
		"aaaaaaaa-1": "uma coisa que precisa revisar na web é a notificação, estou…",
		"bbbbbbbb-2": "Título do Claude",
		"cccccccc-3": "cccccccc",
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("%s: %q, want %q", id, got[id], w)
		}
	}
}
