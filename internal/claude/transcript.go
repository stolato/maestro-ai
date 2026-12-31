package claude

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/renderer/html"

	"github.com/stolato/maestro-ai/internal/lang"
)

// Markdown is shared by the threads and the project documents. Goldmark drops raw HTML and javascript: links unless html.WithUnsafe is set. Keep it off:
// the page can call Send, and transcripts quote untrusted text.
var Markdown = goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithRendererOptions(html.WithHardWraps()))

// The transcript layout under ~/.claude/projects is internal to Claude Code.
// shortcut: read directly from disk, revisit if a CLI update changes the format.

type Entry struct {
	Role string `json:"role"` // user | assistant | tool | note
	Text string `json:"text"`
	HTML string `json:"html"` // assistant only
	Time string `json:"time"`
}

type Thread struct {
	Entries []Entry `json:"entries"`
	Offset  int64   `json:"offset"`
}

type Agent struct {
	ID          string  `json:"id"`
	Type        string  `json:"type"`
	Description string  `json:"description"`
	Status      string  `json:"status"` // running | done | stopped | interrupted
	Updated     int64   `json:"updated"`
	Context     int     `json:"context"`
	Cost        float64 `json:"cost"`
	Model       string  `json:"model"`
}

type Session struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Updated int64  `json:"updated"`
}

var nonAlnum = regexp.MustCompile(`[^a-zA-Z0-9]`)

func TranscriptDir(project string) string {
	home, _ := os.UserHomeDir()
	if p, err := filepath.EvalSymlinks(project); err == nil {
		project = p
	}
	return filepath.Join(home, ".claude", "projects", nonAlnum.ReplaceAllString(project, "-"))
}

// ReadThread returns the entries after offset. A half-written last line is left for the next call.
func ReadThread(path string, offset int64) (Thread, error) {
	t := Thread{Entries: []Entry{}, Offset: offset}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return t, nil // new conversation: the file appears with the first message
	}
	if err != nil {
		return t, err
	}
	defer f.Close()
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return t, err
	}
	r := bufio.NewReaderSize(f, 1<<20)
	for {
		line, err := r.ReadBytes('\n')
		if err == io.EOF {
			return t, nil
		}
		if err != nil {
			return t, err
		}
		t.Offset += int64(len(line))
		t.Entries = append(t.Entries, parseLine(line)...)
	}
}

// readMidTurn returns a message of the user that the PM read while working. Claude Code keeps those only as attachments,
// written when the PM gets them. Messages of agents and notices use the same record, with another origin.
func readMidTurn(line []byte) []Entry {
	var d struct {
		Timestamp  string `json:"timestamp"`
		Attachment struct {
			Type   string          `json:"type"`
			Mode   string          `json:"commandMode"`
			IsMeta bool            `json:"isMeta"`
			Prompt json.RawMessage `json:"prompt"`
			Origin struct {
				Kind string `json:"kind"`
			} `json:"origin"`
		} `json:"attachment"`
	}
	a := &d.Attachment
	if json.Unmarshal(line, &d) != nil || a.Type != "queued_command" || a.Mode != "prompt" || a.IsMeta || (a.Origin.Kind != "" && a.Origin.Kind != "human") {
		return nil
	}
	var text string
	if json.Unmarshal(a.Prompt, &text) != nil {
		var blocks []struct{ Type, Text string }
		json.Unmarshal(a.Prompt, &blocks)
		var parts []string
		for _, b := range blocks {
			if b.Type == "text" {
				parts = append(parts, b.Text)
			}
		}
		text = strings.Join(parts, "\n")
	}
	if text = strings.TrimSpace(text); text == "" {
		return nil
	}
	return []Entry{{Role: "user", Text: text, Time: d.Timestamp}}
}

// parseLine also turns the answers into HTML.
func parseLine(line []byte) []Entry {
	out := readLine(line)
	for i, e := range out {
		var buf bytes.Buffer
		if e.Role == "assistant" && Markdown.Convert([]byte(e.Text), &buf) == nil {
			out[i].HTML = buf.String()
		}
	}
	return out
}

func readLine(line []byte) []Entry {
	if bytes.Contains(line, []byte(`"queued_command"`)) && bytes.Contains(line, []byte(`"type":"attachment"`)) {
		return readMidTurn(line)
	}
	if !bytes.Contains(line, []byte(`"message"`)) && !bytes.Contains(line, []byte(`"local_command"`)) {
		return nil
	}
	var d struct {
		Type      string `json:"type"`
		Subtype   string `json:"subtype"`
		Content   string `json:"content"` // of a local_command
		IsMeta    bool   `json:"isMeta"`
		IsCompact bool   `json:"isCompactSummary"`
		Timestamp string `json:"timestamp"`
		Origin    struct {
			Kind string `json:"kind"`
		} `json:"origin"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
		ToolResult json.RawMessage `json:"toolUseResult"` // its shape depends on the tool
	}
	if json.Unmarshal(line, &d) != nil || d.IsMeta {
		return nil
	}
	if d.Type == "system" && d.Subtype == "local_command" {
		if e, ok := readCommand(strings.TrimSpace(d.Content)); ok && e.Text != "" {
			e.Time = d.Timestamp
			return []Entry{e}
		}
		return nil
	}
	if d.Type != "user" && d.Type != "assistant" {
		return nil
	}
	if text := decisions(d.ToolResult); text != "" {
		return []Entry{{Role: "user", Text: text, Time: d.Timestamp}}
	}
	type block struct {
		Type  string         `json:"type"`
		Text  string         `json:"text"`
		Name  string         `json:"name"`
		Input map[string]any `json:"input"`
	}
	var blocks []block
	var text string
	if json.Unmarshal(d.Message.Content, &text) == nil {
		blocks = []block{{Type: "text", Text: text}}
	} else if json.Unmarshal(d.Message.Content, &blocks) != nil {
		return nil
	}
	var out []Entry
	for _, b := range blocks {
		e := Entry{Role: d.Type, Text: strings.TrimSpace(b.Text), Time: d.Timestamp}
		switch {
		case b.Type == "tool_use":
			e.Role, e.Text = "tool", b.Name+ToolDetail(b.Input)
		case b.Type != "text" || e.Text == "":
			continue
		case d.Origin.Kind == "task-notification":
			e.Role, e.Text = "note", cmp.Or(between(e.Text, "<summary>", "</summary>"), lang.T("Agente terminou uma tarefa"))
		case d.IsCompact:
			e.Role, e.Text = "note", lang.T("Conversa anterior resumida")
		case d.Type == "user":
			if c, ok := readCommand(e.Text); ok {
				if c.Text == "" {
					continue
				}
				e.Role, e.Text = c.Role, c.Text
			}
		}
		out = append(out, e)
	}
	return out
}

var ansi = regexp.MustCompile(`\x1b\[[0-9;]*m`)

// readCommand turns the tags Claude Code writes for a / command into what the user typed, or into what the command answered.
// The text is empty when it answered nothing.
func readCommand(text string) (Entry, bool) {
	for _, tag := range []string{"local-command-stdout", "local-command-stderr"} {
		if strings.HasPrefix(text, "<"+tag+">") {
			answer := strings.TrimSpace(ansi.ReplaceAllString(between(text, "<"+tag+">", "</"+tag+">"), ""))
			if answer == "(no content)" {
				answer = ""
			}
			return Entry{Role: "assistant", Text: answer}, true
		}
	}
	if strings.HasPrefix(text, "<command-name>") || strings.HasPrefix(text, "<command-message>") {
		typed := between(text, "<command-name>", "</command-name>") + " " + between(text, "<command-args>", "</command-args>")
		return Entry{Role: "user", Text: strings.TrimSpace(typed)}, true
	}
	return Entry{}, false
}

// decisions turns the user's answers to AskUserQuestion into text, so the conversation keeps a record of them.
func decisions(result json.RawMessage) string {
	var r struct {
		Questions []struct {
			Question string `json:"question"`
		} `json:"questions"`
		Answers map[string]string `json:"answers"`
	}
	if json.Unmarshal(result, &r) != nil {
		return ""
	}
	var out []string
	for _, q := range r.Questions {
		if a := r.Answers[q.Question]; a != "" {
			out = append(out, q.Question+"\n→ "+a)
		}
	}
	return strings.Join(out, "\n\n")
}

func ToolDetail(in map[string]any) string {
	for _, k := range []string{"description", "command", "file_path", "pattern", "query", "url", "skill"} {
		if s, ok := in[k].(string); ok && s != "" {
			return ": " + s
		}
	}
	return ""
}

func between(s, from, to string) string {
	if _, rest, ok := strings.Cut(s, from); ok {
		if mid, _, ok := strings.Cut(rest, to); ok {
			return mid
		}
	}
	return ""
}

// ListAgents reports the subagents of a session. aliveSince is zero when no process owns the session.
func ListAgents(sessionDir string, aliveSince time.Time) []Agent {
	out := []Agent{}
	metas, _ := filepath.Glob(filepath.Join(sessionDir, "subagents", "agent-*.meta.json"))
	for _, m := range metas {
		base := strings.TrimSuffix(m, ".meta.json")
		raw, err := os.ReadFile(m)
		if err != nil {
			continue
		}
		var d struct {
			AgentType   string `json:"agentType"`
			Description string `json:"description"`
			Finished    bool   `json:"finished"`
			Stopped     bool   `json:"stoppedByUser"`
		}
		log, err1 := os.Stat(base + ".jsonl")
		meta, err2 := os.Stat(m)
		if json.Unmarshal(raw, &d) != nil || err1 != nil || err2 != nil {
			continue
		}
		// An ended agent that writes again was resumed with a new message.
		open := !(d.Finished || d.Stopped) || log.ModTime().Sub(meta.ModTime()) > 2*time.Second
		status := "done"
		if d.Stopped {
			status = "stopped"
		}
		if open {
			status = "interrupted"
			if !aliveSince.IsZero() && log.ModTime().After(aliveSince) {
				status = "running"
			}
		}
		out = append(out, Agent{
			ID: strings.TrimPrefix(filepath.Base(base), "agent-"), Type: d.AgentType,
			Description: d.Description, Status: status, Updated: log.ModTime().UnixMilli(),
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if a, b := out[i].Status == "running", out[j].Status == "running"; a != b {
			return a
		}
		return out[i].Updated > out[j].Updated
	})
	return out
}

// ListSessions returns the latest conversations, at most limit.
func ListSessions(dir string, limit int) []Session {
	out := []Session{}
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	for _, f := range files {
		if st, err := os.Stat(f); err == nil {
			id := strings.TrimSuffix(filepath.Base(f), ".jsonl")
			out = append(out, Session{ID: id, Title: id[:min(8, len(id))], Updated: st.ModTime().UnixMilli()})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Updated > out[j].Updated })
	out = out[:min(limit, len(out))]
	for i := range out {
		path := filepath.Join(dir, out[i].ID+".jsonl")
		if t := Title(path); t != "" {
			out[i].Title = t
		}
	}
	return out
}

// Title names a conversation, empty when nothing was said yet.
func Title(path string) string {
	if t := lastTitle(path); t != "" {
		return t
	}
	return firstPrompt(path)
}

// firstPrompt names a conversation Claude Code gave no title, by the start of its first message, as claude --resume does.
func firstPrompt(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	head, _ := io.ReadAll(io.LimitReader(f, 1<<20))
	for _, line := range bytes.Split(head, []byte("\n")) {
		if bytes.Contains(line, []byte("<command-name>")) {
			continue // /clear or /model says nothing about the conversation
		}
		for _, e := range parseLine(line) {
			if e.Role == "user" && !strings.HasPrefix(e.Text, "<") {
				text := strings.Join(strings.Fields(e.Text), " ")
				if r := []rune(text); len(r) > 60 {
					text = strings.TrimSpace(string(r[:60])) + "…"
				}
				return text
			}
		}
	}
	return ""
}

// lastTitle looks only at the end of the file: transcripts reach tens of MB and the title is rewritten often.
func lastTitle(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	if st, err := f.Stat(); err == nil && st.Size() > 2<<20 {
		f.Seek(-2<<20, io.SeekEnd)
	}
	tail, _ := io.ReadAll(f)
	lines := bytes.Split(tail, []byte("\n"))
	for i := len(lines) - 1; i >= 0; i-- {
		var d struct {
			AITitle string `json:"aiTitle"`
		}
		if bytes.Contains(lines[i], []byte(`"aiTitle"`)) && json.Unmarshal(lines[i], &d) == nil && d.AITitle != "" {
			return d.AITitle
		}
	}
	return ""
}
