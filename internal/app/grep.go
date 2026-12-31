package app

import (
	"bufio"
	"context"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/stolato/maestro-ai/internal/lang"
)

type TextHit struct {
	Path string `json:"path"`
	Line int    `json:"line"`
	Text string `json:"text"` // only the part around what was found, in a long line
}

type TextHits struct {
	Hits []TextHit `json:"hits"`
	Cut  bool      `json:"cut"` // there are more than these
}

const maxTextHits = 500

// SearchText looks for a text in the project's files. The ones Files leaves out are left out here too, and an .env
// shows only the name of the variable.
func (a *App) SearchText(dir, text string, exact bool) (TextHits, error) {
	out := TextHits{Hits: []TextHit{}}
	if dir != a.Project() {
		return out, lang.Error("o projeto aberto mudou")
	}
	if strings.TrimSpace(text) == "" || strings.ContainsAny(text, "\r\n\x00") {
		return out, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	args := []string{"-C", dir, "grep", "--untracked", "-n", "-I", "-z", "--no-color", "--max-count=50", "-F"}
	if !exact {
		args = append(args, "-i")
	}
	cmd := exec.CommandContext(ctx, "git", append(args, "-e", text)...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0")
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return out, err
	}
	if err := cmd.Start(); err != nil {
		return out, err
	}
	r := bufio.NewReader(pipe)
	for len(out.Hits) < maxTextHits {
		line, err := r.ReadString('\n')
		// path \0 line \0 text
		if p := strings.SplitN(strings.TrimSuffix(line, "\n"), "\x00", 3); len(p) == 3 && !secret(p[0]) {
			n, _ := strconv.Atoi(p[1])
			out.Hits = append(out.Hits, TextHit{p[0], n, around(p[2], text, exact)})
		}
		if err != nil {
			break
		}
	}
	out.Cut = len(out.Hits) == maxTextHits
	cancel()
	io.Copy(io.Discard, pipe)
	cmd.Wait() // it fails when nothing is found, or when stopped above
	if ctx.Err() == context.DeadlineExceeded {
		out.Cut = true
	}
	for _, name := range a.Files() {
		if envFile(name) && secret(name) {
			out.Hits = append(out.Hits, envHits(dir, name, text, exact)...)
		}
	}
	slices.SortStableFunc(out.Hits, func(a, b TextHit) int { return strings.Compare(a.Path, b.Path) })
	return out, nil
}

var envName = regexp.MustCompile(`^(export )?[A-Za-z_][A-Za-z0-9_.-]{0,99}$`)

func envHits(dir, name, text string, exact bool) (out []TextHit) {
	root, st, err := openListed(dir, name)
	if err != nil {
		return nil
	}
	defer root.Close()
	if st.Size() > maxColored {
		return nil
	}
	b, err := root.ReadFile(name)
	if err != nil {
		return nil
	}
	quote := "" // the one that opened a value of many lines, as a key, whose lines may look like a name
	for i, line := range strings.Split(string(b), "\n") {
		key, value, ok := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if quote != "" {
			ok = false
			if strings.Contains(line, quote) {
				quote = ""
			}
		} else if ok = ok && envName.MatchString(key); ok && value != "" && strings.Contains("\"'`", value[:1]) && !strings.Contains(value[1:], value[:1]) {
			quote = value[:1]
		}
		if index(line, text, exact) < 0 {
			continue
		}
		if key += "=••••"; !ok {
			key = lang.T("(linha escondida)")
		}
		out = append(out, TextHit{name, i + 1, key})
	}
	return out
}

func index(line, text string, exact bool) int {
	if exact {
		return strings.Index(line, text)
	}
	return strings.Index(strings.ToLower(line), strings.ToLower(text))
}

// around cuts a long line, as in minified files, to what is near the text.
func around(line, text string, exact bool) string {
	line = strings.ToValidUTF8(strings.TrimSpace(line), "\uFFFD")
	if len(line) <= 300 {
		return line
	}
	from := max(0, min(index(line, text, exact), len(line))-80)
	to := min(len(line), from+300)
	for from > 0 && !utf8.RuneStart(line[from]) {
		from--
	}
	for to < len(line) && !utf8.RuneStart(line[to]) {
		to--
	}
	out := line[from:to]
	if from > 0 {
		out = "…" + out
	}
	if to < len(line) {
		out += "…"
	}
	return out
}
