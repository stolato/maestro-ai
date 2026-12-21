package claude

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strings"
	"sync"
)

// price is USD per million tokens. It only weighs one agent against another: the user pays a subscription, not this.
type price struct{ input, write5m, write1h, read, output float64 }

// From platform.claude.com/docs/en/about-claude/pricing, 2026-12-21.
// shortcut: models not listed count as Opus, add them here when agents start using others.
func priceOf(model string, context int) price {
	switch {
	case strings.Contains(model, "haiku") && context > 100_000:
		return price{0.5, 0.625, 1, 0.05, 2.5}
	case strings.Contains(model, "haiku"):
		return price{0.1, 0.125, 0.2, 0.01, 0.5}
	case strings.Contains(model, "sonnet"):
		return price{2, 2.5, 4, 0.1, 10}
	case strings.Contains(model, "fable"):
		return price{8, 10, 16, 0.2, 40}
	}
	return price{4, 5, 8, 0.2, 20}
}

// tally adds up one transcript, reading only what was appended since the last call.
type tally struct {
	offset  int64
	byID    map[string]float64 // a message spans several lines that repeat its usage
	cost    float64
	context int // tokens the last request sent
	model   string
}

type Tallies struct {
	mu    sync.Mutex
	files map[string]*tally
}

func (ts *Tallies) Read(path string) (cost float64, context int, model string) {
	ts.mu.Lock()
	defer ts.mu.Unlock()
	if ts.files == nil {
		ts.files = map[string]*tally{}
	}
	t := ts.files[path]
	if t == nil {
		t = &tally{byID: map[string]float64{}}
		ts.files[path] = t
	}
	f, err := os.Open(path)
	if err != nil {
		return t.cost, t.context, t.model
	}
	defer f.Close()
	if st, err := f.Stat(); err != nil || st.Size() == t.offset {
		return t.cost, t.context, t.model
	}
	if _, err := f.Seek(t.offset, io.SeekStart); err != nil {
		return t.cost, t.context, t.model
	}
	for r := bufio.NewReaderSize(f, 1<<20); ; {
		line, err := r.ReadBytes('\n')
		if err != nil {
			return t.cost, t.context, t.model // a half-written line is read next time
		}
		t.offset += int64(len(line))
		t.add(line)
	}
}

func (t *tally) add(line []byte) {
	if !bytes.Contains(line, []byte(`"usage"`)) && !bytes.Contains(line, []byte(`"compact_boundary"`)) {
		return
	}
	var d struct {
		Type    string `json:"type"`
		Subtype string `json:"subtype"`
		Compact struct {
			PostTokens int `json:"postTokens"`
		} `json:"compactMetadata"`
		Message struct {
			ID    string `json:"id"`
			Model string `json:"model"`
			Usage struct {
				Input  int `json:"input_tokens"`
				Read   int `json:"cache_read_input_tokens"`
				Write  int `json:"cache_creation_input_tokens"`
				Output int `json:"output_tokens"`
				Detail struct {
					Hour int `json:"ephemeral_1h_input_tokens"`
				} `json:"cache_creation"`
			} `json:"usage"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &d) != nil {
		return
	}
	if d.Subtype == "compact_boundary" {
		t.context = d.Compact.PostTokens
		return
	}
	m, u := d.Message, d.Message.Usage
	if d.Type != "assistant" || m.ID == "" || m.Model == "<synthetic>" {
		return
	}
	t.model = m.Model
	t.context = u.Input + u.Read + u.Write
	p := priceOf(m.Model, t.context)
	cost := (float64(u.Input)*p.input + float64(u.Read)*p.read + float64(u.Write-u.Detail.Hour)*p.write5m +
		float64(u.Detail.Hour)*p.write1h + float64(u.Output)*p.output) / 1e6
	t.cost += cost - t.byID[m.ID]
	t.byID[m.ID] = cost
}
