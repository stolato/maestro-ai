package claude

import (
	"bufio"
	"bytes"
	"os"
	"runtime"
	"strings"
	"sync"
	"unicode"
)

// Hit is a message with all the words searched, and the part of it around the first one.
type Hit struct {
	Role   string `json:"role"`
	Time   string `json:"time"`
	Before string `json:"before"`
	Match  string `json:"match"`
	After  string `json:"after"`
}

type Result struct {
	Total int
	Hits  []Hit // the latest first
}

const maxHits = 3

var accents = func() map[rune]rune {
	m := map[rune]rune{}
	for to, from := range map[rune]string{'a': "áàâãäå", 'c': "ç", 'e': "éèêë", 'i': "íìîï", 'n': "ñ", 'o': "óòôõö", 'u': "úùûü"} {
		for _, r := range from {
			m[r] = to
		}
	}
	return m
}()

// fold ignores case and accents. It keeps one rune for each, so a position is the same in both.
func fold(s string) []rune {
	out := []rune(s)
	for i, r := range out {
		r = unicode.ToLower(r)
		if to, ok := accents[r]; ok {
			r = to
		}
		out[i] = r
	}
	return out
}

// Search reads the conversations and returns those with a message that has all the words of text.
func Search(paths []string, text string) map[string]Result {
	var words []string
	for _, w := range strings.Fields(text) {
		words = append(words, string(fold(w)))
	}
	out := map[string]Result{}
	if len(words) == 0 {
		return out
	}
	var mu sync.Mutex
	var wg sync.WaitGroup
	next := make(chan string)
	for range min(4, runtime.NumCPU()) {
		wg.Go(func() {
			for path := range next {
				if r := searchFile(path, words); r.Total > 0 {
					mu.Lock()
					out[path] = r
					mu.Unlock()
				}
			}
		})
	}
	for _, p := range paths {
		next <- p
	}
	close(next)
	wg.Wait()
	return out
}

func searchFile(path string, words []string) (r Result) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	in := bufio.NewReaderSize(f, 1<<20)
	for {
		line, err := in.ReadBytes('\n')
		if err != nil {
			return // a half-written last line is left out
		}
		// Most of a transcript is what tools returned: skipped before the costly parsing, except the user's decisions.
		if bytes.Contains(line, []byte(`"tool_result"`)) && !bytes.Contains(line, []byte(`"answers"`)) {
			continue
		}
		for _, e := range readLine(line) {
			if e.Role != "user" && e.Role != "assistant" {
				continue
			}
			if h, ok := match(e, words); ok {
				r.Total++
				r.Hits = append([]Hit{h}, r.Hits[:min(maxHits-1, len(r.Hits))]...)
			}
		}
	}
}

func match(e Entry, words []string) (Hit, bool) {
	folded := string(fold(e.Text))
	for _, w := range words {
		if !strings.Contains(folded, w) {
			return Hit{}, false
		}
	}
	text := []rune(e.Text)
	from := len([]rune(folded[:strings.Index(folded, words[0])]))
	to := from + len([]rune(words[0]))
	start, end := max(0, from-60), min(len(text), to+140)
	h := Hit{Role: e.Role, Time: e.Time, Before: string(text[start:from]), Match: string(text[from:to]), After: string(text[to:end])}
	if start > 0 {
		h.Before = "…" + h.Before
	}
	if end < len(text) {
		h.After += "…"
	}
	return h, true
}
