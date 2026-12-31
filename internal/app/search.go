package app

import (
	"cmp"
	"path/filepath"
	"slices"

	"github.com/stolato/maestro-ai/internal/claude"
	"github.com/stolato/maestro-ai/internal/lang"
)

type Found struct {
	Project string       `json:"project"`
	SID     string       `json:"sid"`
	Title   string       `json:"title"`
	Total   int          `json:"total"` // messages found in the conversation
	Hits    []claude.Hit `json:"hits"`  // the latest of them
}

const maxFound = 40

// Search looks for the words in the conversations of all known projects, the one with the latest message first.
func (a *App) Search(text string) []Found {
	a.mu.Lock()
	dirs := a.known()
	a.mu.Unlock()
	out, byPath, paths := []Found{}, map[string]string{}, []string{}
	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(claude.TranscriptDir(dir), "*.jsonl"))
		for _, f := range files {
			if byPath[f] == "" {
				byPath[f] = dir
				paths = append(paths, f)
			}
		}
	}
	for path, r := range claude.Search(paths, text) {
		id := filepath.Base(path)
		out = append(out, Found{Project: byPath[path], SID: id[:len(id)-len(".jsonl")], Total: r.Total, Hits: r.Hits})
	}
	slices.SortFunc(out, func(x, y Found) int {
		return cmp.Or(cmp.Compare(y.Hits[0].Time, x.Hits[0].Time), cmp.Compare(x.SID, y.SID))
	})
	out = out[:min(maxFound, len(out))]
	for i := range out {
		out[i].Title = cmp.Or(claude.Title(filepath.Join(claude.TranscriptDir(out[i].Project), out[i].SID+".jsonl")), lang.T("Conversa sem título"))
	}
	return out
}
