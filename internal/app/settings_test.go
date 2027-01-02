package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSetModel(t *testing.T) {
	body := "corpo\nmodel: isto é texto\n"
	for _, c := range []struct{ name, in, model, want string }{
		{"adds", "---\nname: ux\n---\n" + body, "sonnet", "---\nname: ux\nmodel: sonnet\n---\n" + body},
		{"replaces", "---\nmodel: opus\nname: ux\n---\n" + body, "haiku", "---\nname: ux\nmodel: haiku\n---\n" + body},
		{"removes", "---\nname: ux\nmodel: opus\n---\n" + body, "", "---\nname: ux\n---\n" + body},
		{"keeps CRLF", "---\r\nname: ux\r\n---\r\n" + body, "opus", "---\r\nname: ux\r\nmodel: opus\r\n---\r\n" + body},
	} {
		if got, err := setModel(c.in, c.model); err != nil || got != c.want {
			t.Errorf("%s: %q %v", c.name, got, err)
		}
	}
	if _, err := setModel("sem cabeçalho", "opus"); err == nil {
		t.Error("a file without a header must not be changed")
	}
}

func TestSetAgentModelStaysInsideAgents(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, ".claude", "agents"), 0o700)
	f := filepath.Join(dir, ".claude", "agents", "ux.md")
	os.WriteFile(f, []byte("---\nname: ux\n---\nx"), 0o600)
	a := &App{project: dir}
	if err := a.SetAgentModel("ux", "sonnet"); err != nil {
		t.Fatal(err)
	}
	if got := a.AgentModels(); len(got) != 1 || got[0] != (AgentModel{"ux", "sonnet"}) {
		t.Errorf("%+v", got)
	}
	if a.SetAgentModel("ux", "x\nhooks: evil") == nil || a.SetAgentModel("../../../etc/x", "opus") == nil {
		t.Error("unknown models and paths outside the project must be refused")
	}
}

// A PM stopped by the limit goes on alone after the reset, but only if the user asked for it.
func TestAutoResume(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_AGENTS_DIR", filepath.Join(home, "cfg"))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	fake := `#!/bin/sh
[ "$1" = agents ] && { echo '[]'; exit; }
while read -r line; do echo "$line" >> "$HOME/got"; case "$line" in
*Continue*) echo '{"type":"rate_limit_event","rate_limit_info":{"status":"allowed"}}'; echo '{"type":"result","subtype":"success","result":""}';;
*'"type":"user"'*) echo '{"type":"rate_limit_event","rate_limit_info":{"status":"rejected","resetsAt":2000000000}}'; echo '{"type":"result","is_error":true,"result":"limit"}';;
esac; done
`
	os.WriteFile(filepath.Join(bin, "claude"), []byte(fake), 0o700)
	os.WriteFile(filepath.Join(bin, "caffeinate"), []byte("#!/bin/sh\nexec sleep 30\n"), 0o700)
	a := &App{project: home, procs: map[string]*proc{}, outside: map[string]external{}, errs: map[string]string{}}
	const sid = "21111111-2222-3333-4444-555555555555"
	if err := a.Send(sid, "oi"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.keepAwake(false); a.releaseIdle(); time.Sleep(300 * time.Millisecond) })
	eventually(t, "limit", func() bool { s := a.State(sid); return s.Limited == 2000000000000 && !s.Busy })
	sent := func() bool {
		b, _ := os.ReadFile(filepath.Join(home, "got"))
		return strings.Contains(string(b), "Continue")
	}
	after := time.Unix(2000000000, 0).Add(2 * time.Minute)

	a.watch(after)
	if a.caffeinate != nil {
		t.Error("nothing to stay awake for")
	}
	if err := a.SaveSettings(Settings{AutoResume: true}); err != nil {
		t.Fatal(err)
	}
	a.watch(after.Add(-10 * time.Minute))
	if a.caffeinate == nil {
		t.Error("must stay awake until the reset")
	}
	time.Sleep(200 * time.Millisecond)
	if sent() {
		t.Fatal("sent before the user allowed it or before the reset")
	}
	a.watch(after)
	eventually(t, "resume", sent)
	eventually(t, "limit cleared", func() bool { s := a.State(sid); return s.Limited == 0 && !s.Busy })
	a.watch(after)
	if a.caffeinate != nil {
		t.Error("must let the Mac sleep when the work ends")
	}
}

func TestAgentsChangedAndBoss(t *testing.T) {
	dir, config := t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	start := time.Now().Add(-time.Hour)
	if agentsChanged(dir, start) || boss(dir) != "Claude" {
		t.Error("a project without agents is a plain chat")
	}
	agents := filepath.Join(dir, ".claude", "agents")
	os.MkdirAll(agents, 0o700)
	f := filepath.Join(agents, "ux.md")
	os.WriteFile(f, []byte("---\nname: ux\n---\nx"), 0o600)
	if !agentsChanged(dir, start) || boss(dir) != "PM" {
		t.Error("a new agent must be noticed")
	}
	old := start.Add(-time.Hour)
	os.Chtimes(f, old, old)
	os.Chtimes(agents, old, old)
	if agentsChanged(dir, start) {
		t.Error("nothing changed since the start")
	}
	skills := filepath.Join(config, "plugins", "installed_plugins.json")
	os.Mkdir(filepath.Dir(skills), 0o700)
	os.WriteFile(skills, []byte("{}"), 0o600)
	if !agentsChanged(dir, start) {
		t.Error("new skills must be noticed")
	}
	os.Chtimes(skills, old, old)
	os.Chtimes(f, time.Now(), time.Now())
	if !agentsChanged(dir, start) {
		t.Error("an edited agent must be noticed")
	}
}

func TestBadge(t *testing.T) {
	for _, c := range []struct {
		working, waiting int
		want             string
	}{{0, 0, ""}, {1, 0, "1"}, {12, 0, "12"}, {3, 1, "!"}, {0, 2, "!"}} {
		if got := badge(c.working, c.waiting); got != c.want {
			t.Errorf("badge(%d, %d) = %q, want %q", c.working, c.waiting, got, c.want)
		}
	}
}

func TestPermission(t *testing.T) {
	home, bin := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_AGENTS_DIR", filepath.Join(home, "cfg"))
	t.Setenv("PATH", bin+":"+os.Getenv("PATH"))
	os.WriteFile(filepath.Join(bin, "claude"), []byte(`#!/bin/sh
[ "$1" = agents ] && { echo '[]'; exit; }
echo "args $*" >> "$HOME/got"
while read -r line; do echo "$line" >> "$HOME/got"; case "$line" in *'"type":"user"'*) echo '{"type":"result","subtype":"success","result":""}';; esac; done
`), 0o700)
	a := &App{project: home, procs: map[string]*proc{}, outside: map[string]external{}, errs: map[string]string{}}
	got := func(text string) func() bool {
		return func() bool { b, _ := os.ReadFile(filepath.Join(home, "got")); return strings.Contains(string(b), text) }
	}
	for _, mode := range []string{"bypassPermissions", "dontAsk", "x"} {
		if a.SaveSettings(Settings{Permission: mode}) == nil {
			t.Errorf("%s must be refused", mode)
		}
	}
	if err := a.Send("31111111-2222-3333-4444-555555555555", "oi"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { a.releaseIdle(); time.Sleep(300 * time.Millisecond) })
	eventually(t, "auto by default", got("--permission-mode auto "))
	if err := a.SaveSettings(Settings{Permission: "default"}); err != nil {
		t.Fatal(err)
	}
	eventually(t, "a running PM changes at once", got(`"mode":"default"`))
	if got("set_model")() {
		t.Error("the model did not change")
	}
	if err := a.Send("41111111-2222-3333-4444-555555555555", "oi"); err != nil {
		t.Fatal(err)
	}
	eventually(t, "the next PM starts with it", got("--permission-mode default "))
	// A file edited by hand must not give more than the page offers.
	os.WriteFile(settingsFile(), []byte(`{"permission":"bypassPermissions"}`), 0o600)
	if m := a.Settings().permissionMode(); m != "auto" {
		t.Errorf("unknown mode became %s", m)
	}
}
