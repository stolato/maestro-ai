package app

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSetLatest(t *testing.T) {
	commit := "60f1a033fb09ad4ae834543749c3cec78fea9721"
	github := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/o/far/" + commit + "/sub/.claude-plugin/plugin.json":
			fmt.Fprint(w, `{"version":"3.0"}`)
		case "/o/plain/" + commit + "/.claude-plugin/plugin.json":
			fmt.Fprint(w, `{}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer github.Close()
	defer func(before string) { rawGitHub = before }(rawGitHub)
	rawGitHub = github.URL

	store, config := t.TempDir(), t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	write := func(file, text string) {
		os.MkdirAll(filepath.Dir(file), 0o700)
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(store, "near", ".claude-plugin", "plugin.json"), `{"version":"2.0"}`)
	write(filepath.Join(store, ".claude-plugin", "marketplace.json"), `{"plugins":[
		{"name":"near","version":"1.9","source":"./near"},
		{"name":"listed","version":"1.1","source":"./none"},
		{"name":"far","source":{"source":"git-subdir","url":"https://github.com/o/far.git","path":"sub","sha":"`+commit+`"}},
		{"name":"plain","source":{"source":"github","repo":"o/plain","sha":"`+commit+`"}},
		{"name":"gone","source":{"source":"github","repo":"o/gone"}}]}`)
	write(filepath.Join(config, "plugins", "plugin-directory-cache-v2.json"), `{"entryNames":{"1":"both","2":"bare"},"listings":[
		{"id":"1","release":{"version":"0.0.1"},"source":{"repository":{"reviewed_commit":"`+commit+`"}}},
		{"id":"2","source":{"repository":{"reviewed_commit":"`+commit+`"}}}]}`)

	want := map[string]string{"near@s": "2.0", "listed@s": "1.1", "far@s": "3.0", "plain@s": "60f1a033fb09", "gone@s": "", "missing@s": "", "x@unknown": "",
		"both@" + openDirectory: "0.0.1-60f1a033fb09", "bare@" + openDirectory: "60f1a033fb09", "other@" + openDirectory: ""}
	list := `{"installed":[`
	for id := range want {
		list += `{"id":"` + id + `","scope":"user"},`
	}
	m, err := parseMarket([]byte(list[:len(list)-1]+`]}`), []byte(`[]`), "")
	if err != nil {
		t.Fatal(err)
	}
	setLatest(m.Plugins, []byte(`[{"name":"s","installLocation":"`+store+`"}]`))
	for _, p := range m.Plugins {
		if p.Latest != want[p.ID] {
			t.Errorf("%s: %q, want %q", p.ID, p.Latest, want[p.ID])
		}
	}
}
