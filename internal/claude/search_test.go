package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSearch(t *testing.T) {
	dir := t.TempDir()
	write := func(name string, lines ...string) string {
		path := filepath.Join(dir, name)
		os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600)
		return path
	}
	a := write("a.jsonl",
		`{"type":"user","timestamp":"1","message":{"content":"Vamos usar SQLite?"}}`,
		`{"type":"assistant","timestamp":"2","message":{"content":[{"type":"text","text":"Decisão: **SQLite**, com ação única.\nPronto"},{"type":"tool_use","name":"Bash","input":{"command":"sqlite decisao"}}]}}`,
		`{"type":"user","timestamp":"3","message":{"content":[{"type":"tool_result","content":"decisao sqlite"}]}}`,
		`{"type":"user","isMeta":true,"timestamp":"4","message":{"content":"decisao sqlite"}}`,
		`{"type":"user","timestamp":"5","message":{"content":[{"type":"tool_result","content":"x"}]},"toolUseResult":{"questions":[{"question":"Qual banco?"}],"answers":{"Qual banco?":"Postgres"}}}`)
	b := write("b.jsonl", strings.Repeat(`{"type":"user","timestamp":"1","message":{"content":"sqlite"}}`+"\n", 5))
	all := []string{a, b, filepath.Join(dir, "missing.jsonl")}

	r := Search(all, "DECISAO  sqlite")
	if len(r) != 1 || r[a].Total != 1 || r[a].Hits[0].Time != "2" || r[a].Hits[0].Match != "Decisão" || !strings.HasPrefix(r[a].Hits[0].After, ": **SQLite**, com ação") {
		t.Errorf("%+v", r)
	}
	if r := Search(all, "sqlite"); r[a].Total != 2 || r[a].Hits[0].Time != "2" || r[b].Total != 5 || len(r[b].Hits) != maxHits {
		t.Errorf("%+v", r)
	}
	if r := Search(all, "postgres"); r[a].Total != 1 {
		t.Errorf("a decision of the user was not found: %+v", r)
	}
	if r := Search(all, " "); len(r) != 0 {
		t.Errorf("%+v", r)
	}
}
