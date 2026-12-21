package main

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
	th, err := readThread(f, 0)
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
		if got := listAgents(dir, since); len(got) != 1 || got[0].Status != c.want {
			t.Errorf("%s: got %+v, want %s", c.name, got, c.want)
		}
	}
}

func TestStartRefusesSessionOpenElsewhere(t *testing.T) {
	a := &App{procs: map[string]*proc{}, outside: map[string]external{"s": {}}, errs: map[string]string{}}
	if _, err := a.start("s"); err == nil || len(a.procs) != 0 {
		t.Fatal("two processes would write to the same conversation")
	}
}
