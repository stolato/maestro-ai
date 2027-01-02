package app

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestParseMarket(t *testing.T) {
	dir := t.TempDir()
	os.Mkdir(filepath.Join(dir, ".claude-plugin"), 0o700)
	os.WriteFile(filepath.Join(dir, ".claude-plugin", "plugin.json"), []byte(`{"description":"Faz menos"}`), 0o600)
	path, _ := json.Marshal(dir)
	m, err := parseMarket([]byte(`{"installed":[
		{"id":"lazy@other","version":"1.0","scope":"user","installPath":`+string(path)+`},
		{"id":"theirs@other","version":"1.0","scope":"project","projectPath":"/b"},
		{"id":"mine@other","version":"1.0","scope":"local","projectPath":"/a"},
		{"id":"core@builtin","version":"unknown","scope":"user"}],
	"available":[
		{"pluginId":"mine@other","name":"mine","marketplaceName":"other"},
		{"pluginId":"z@open","name":"z","description":"Z","marketplaceName":"open","source":{"source":"url","url":"https://github.com/z/z.git"}},
		{"pluginId":"a@open","name":"a","marketplaceName":"open","source":{"source":"github","repo":"a/a"}},
		{"pluginId":"few@claude-plugins-official","name":"few","marketplaceName":"claude-plugins-official","installCount":3,"source":"./few"},
		{"pluginId":"many@claude-plugins-official","name":"many","marketplaceName":"claude-plugins-official","installCount":9}]}`),
		[]byte(`[{"name":"other","source":"github","repo":"o/other"}]`), "/a")
	if err != nil {
		t.Fatal(err)
	}
	want := []Plugin{
		{ID: "many@claude-plugins-official", Name: "many", Store: officialStore, Installs: 9},
		{ID: "few@claude-plugins-official", Name: "few", Store: officialStore, Installs: 3},
		{ID: "lazy@other", Name: "lazy", Text: "Faz menos", Store: "other", Installed: true, Scope: "user", Version: "1.0"},
		{ID: "mine@other", Name: "mine", Store: "other", Installed: true, Scope: "local", Version: "1.0"},
		{ID: "z@open", Name: "z", Text: "Z", Store: "open", Source: "https://github.com/z/z.git"},
		{ID: "a@open", Name: "a", Store: "open", Source: "a/a"},
	}
	if len(m.Plugins) != len(want) {
		t.Fatalf("%+v", m.Plugins)
	}
	for i := range want {
		if m.Plugins[i] != want[i] {
			t.Errorf("%d: %+v, want %+v", i, m.Plugins[i], want[i])
		}
	}
	if len(m.Stores) != 1 || m.Stores[0] != (Store{"other", "o/other"}) {
		t.Errorf("%+v", m.Stores)
	}
}

func TestPluginAnswers(t *testing.T) {
	failed := errors.New("exit status 1")
	for _, c := range []struct{ out, printed, want string }{
		{"Trying…\n" + `{"outcome":"failed","message":"not found"}` + "\n", "✘ other", "not found"},
		{"", "✘ printed\n", "✘ printed"},
		{"", "", "exit status 1"},
	} {
		if got := pluginFault([]byte(c.out), c.printed, failed).Error(); got != c.want {
			t.Errorf("%q, want %q", got, c.want)
		}
	}
	if got := updatedTo([]byte(`{"oldVersion":"1","newVersion":"2"}`)); got != "2" {
		t.Error(got)
	}
	if got := updatedTo([]byte(`{"oldVersion":"2","newVersion":"2"}`)); got != "" {
		t.Error(got)
	}
}

// What the page sends must never be read as an option of the command.
func TestPluginNamesAreChecked(t *testing.T) {
	a := &App{}
	for _, id := range []string{"", "x", "--yes", "-x@y", "x@-y", "x y@z", "x@y@z"} {
		if a.InstallPlugin(id) == nil || a.RemovePlugin(id, "user") == nil {
			t.Errorf("%q accepted", id)
		}
		if _, err := a.UpdatePlugin(id, "user"); err == nil {
			t.Errorf("%q accepted", id)
		}
	}
	if a.RemovePlugin("x@y", "--yes") == nil {
		t.Error("scope accepted")
	}
	for _, s := range []string{"", " ", "--scope"} {
		if a.AddStore(s) == nil || a.RemoveStore(s) == nil {
			t.Errorf("store %q accepted", s)
		}
	}
}
