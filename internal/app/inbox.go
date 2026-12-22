package app

import (
	"bytes"
	"cmp"
	"path/filepath"
	"slices"
	"time"

	"github.com/stolato/maestro-ai/internal/claude"
)

// Everything waiting for the user, in all projects: decisions, answers not seen yet and queues that stopped.

// News is an answer the user has not seen.
type News struct {
	project string
	text    string
	failed  bool
	at      time.Time
}

type InboxItem struct {
	SID     string   `json:"sid"`
	Project string   `json:"project"`
	Title   string   `json:"title"`
	Boss    string   `json:"boss"`
	Request *Request `json:"request"` // the first one waiting
	Who     string   `json:"who"`     // asks it
	News    bool     `json:"news"`
	Failed  bool     `json:"failed"`
	Text    string   `json:"text"` // the answer, or what the PM said before asking
	HTML    string   `json:"html"`
	At      int64    `json:"at"`
	Queued  int      `json:"queued"`
	Held    string   `json:"held"`
}

// tell keeps an answer until the user sees it. Call with a.mu held.
func (a *App) tell(p *proc, text string, failed bool) {
	if a.news == nil {
		a.news = map[string]News{}
	}
	a.news[p.sid] = News{p.project, text, failed, time.Now()}
}

// waiting lists the conversations that need the user, without what must be read from disk. Call with a.mu held.
func (a *App) waiting() []InboxItem {
	items := map[string]*InboxItem{}
	item := func(sid, project string) *InboxItem {
		if items[sid] == nil {
			items[sid] = &InboxItem{SID: sid, Project: project}
		}
		return items[sid]
	}
	for sid, n := range a.news {
		g := item(sid, n.project)
		g.News, g.Failed, g.Text, g.At = true, n.failed, n.text, n.at.UnixMilli()
	}
	for sid, q := range a.queue {
		// Queues from before the inbox did not keep the project: they show only in their conversation.
		if held := a.held(sid); held != "" && q[0].Project != "" {
			g := item(sid, q[0].Project)
			g.Held, g.Queued = held, len(q)
		}
	}
	for sid, p := range a.procs {
		if len(p.pending) == 0 {
			continue
		}
		g, r := item(sid, p.project), p.pending[0]
		g.Request, g.News, g.Failed, g.Text, g.At = &r, false, false, "", p.asked.UnixMilli()
		if r.AgentID == "" {
			g.Text = p.said
		}
	}
	out := []InboxItem{}
	for _, g := range items {
		out = append(out, *g)
	}
	// Decisions first, because somebody is stopped by them; then the oldest.
	slices.SortFunc(out, func(x, y InboxItem) int {
		if (x.Request != nil) != (y.Request != nil) {
			if x.Request != nil {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(x.At, y.At), cmp.Compare(x.SID, y.SID))
	})
	return out
}

func (a *App) Inbox() []InboxItem {
	a.mu.Lock()
	out := a.waiting()
	dirs := make([]string, len(out))
	for i, g := range out {
		dirs[i] = filepath.Join(claude.TranscriptDir(g.Project), g.SID)
	}
	a.mu.Unlock()
	for i := range out {
		g := &out[i]
		g.Title, g.Boss = claude.Title(dirs[i]+".jsonl"), boss(g.Project)
		if g.Request != nil {
			g.Who = asker(dirs[i], g.Boss, *g.Request)
		}
		var buf bytes.Buffer
		if claude.Markdown.Convert([]byte(g.Text), &buf) == nil {
			g.HTML = buf.String()
		}
	}
	return out
}

// asker names who made a request: the PM or one of its agents.
func asker(dir, boss string, r Request) string {
	if r.AgentID != "" {
		for _, g := range claude.ListAgents(dir, time.Time{}) {
			if g.ID == r.AgentID {
				return g.Type
			}
		}
	}
	return boss
}

// Seen takes an answer out of the inbox.
func (a *App) Seen(sid string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.news, sid)
}

// Reply answers a conversation that may be in another project.
func (a *App) Reply(sid, project, text string) error {
	a.mu.Lock()
	n, had := a.news[sid]
	delete(a.news, sid) // before sending: the next answer is new again
	a.mu.Unlock()
	err := a.sendIn(sid, project, text)
	if err != nil && had {
		a.mu.Lock()
		defer a.mu.Unlock()
		if _, newer := a.news[sid]; !newer {
			a.news[sid] = n
		}
	}
	return err
}
