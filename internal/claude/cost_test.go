package claude

import (
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTally(t *testing.T) {
	f := filepath.Join(t.TempDir(), "a.jsonl")
	add := func(s string) {
		w, _ := os.OpenFile(f, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		w.WriteString(s)
		w.Close()
	}
	var ts Tallies
	check := func(what string, cost float64, context int) {
		t.Helper()
		if c, n, _ := ts.Read(f); math.Abs(c-cost) > 1e-9 || n != context {
			t.Errorf("%s: got %v and %d, want %v and %d", what, c, n, cost, context)
		}
	}
	check("missing file", 0, 0)
	msg := `{"type":"assistant","message":{"id":"m1","model":"claude-opus-5-5","usage":{"input_tokens":1000,"cache_read_input_tokens":100000,"cache_creation_input_tokens":3000,"cache_creation":{"ephemeral_1h_input_tokens":1000},"output_tokens":500}}}` + "\n"
	// 1000*4 + 100000*0.2 + 2000*5 + 1000*8 + 500*20 = 52000
	add(msg + msg)
	check("a repeated message counts once", 0.052, 104000)
	half := `{"type":"assistant","message":{"id":"m2","model":"claude-haiku-5-5","usage":{"input_tokens":1000,"output_tokens":1000}}}` + "\n"
	add(half[:40])
	check("half-written line", 0.052, 104000)
	add(half[40:])
	check("other model", 0.052+0.0006, 1000)
	add(`{"type":"system","subtype":"compact_boundary","compactMetadata":{"postTokens":16000}}` + "\n")
	check("compaction frees the context", 0.0526, 16000)
}
