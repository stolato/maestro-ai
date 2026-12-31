package app

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/stolato/maestro-ai/internal/lang"
)

// Messages waiting for the PM to finish what it is doing. They go one at a time, and only after a turn that ended well.

// queueDelay is given after a turn, because an agent that finishes wakes the PM again.
const queueDelay = 4 * time.Second

type Queued struct {
	ID   string `json:"id"`
	Text string `json:"text"`

	Project string `json:"project"`
}

func queueFile() string { return filepath.Join(configDir(), "queue.json") }

func (a *App) loadQueue() {
	if b, err := os.ReadFile(queueFile()); err == nil {
		json.Unmarshal(b, &a.queue)
	}
}

// setQueue keeps the queue on disk, so it survives the app. Call with a.mu held.
func (a *App) setQueue(sid string, items []Queued) error {
	if a.queue == nil {
		a.queue = map[string][]Queued{}
	}
	if a.queue[sid] = items; len(items) == 0 {
		delete(a.queue, sid)
	}
	b, err := json.Marshal(a.queue)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	return os.WriteFile(queueFile(), b, 0o600)
}

func (a *App) Enqueue(sid, text string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	project := a.project
	if p := a.procs[sid]; p != nil {
		project = p.project
	}
	return a.setQueue(sid, append(slices.Clone(a.queue[sid]), Queued{strconv.FormatInt(time.Now().UnixNano(), 36), text, project}))
}

// Unqueue fails when the message was sent in the meantime, so the page does not offer it for editing.
func (a *App) Unqueue(sid, id string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	items := slices.DeleteFunc(slices.Clone(a.queue[sid]), func(q Queued) bool { return q.ID == id })
	if len(items) == len(a.queue[sid]) {
		return lang.Error("esta mensagem já saiu da fila")
	}
	return a.setQueue(sid, items)
}

// SendQueued sends the first message of the queue. The page calls it to go on after a pause.
func (a *App) SendQueued(sid string) error {
	a.mu.Lock()
	if len(a.queue[sid]) == 0 {
		a.mu.Unlock()
		return nil
	}
	q := a.queue[sid][0]
	project := cmp.Or(q.Project, a.project)
	err := a.setQueue(sid, slices.Clone(a.queue[sid][1:]))
	a.mu.Unlock()
	if err == nil {
		err = a.sendIn(sid, project, q.Text)
	}
	if err != nil {
		a.mu.Lock()
		defer a.mu.Unlock()
		a.setQueue(sid, append([]Queued{q}, a.queue[sid]...))
		if p := a.procs[sid]; p != nil {
			p.hold = lang.T("não foi possível enviar: ") + err.Error()
		}
	}
	return err
}

// held tells why the queue does not go on by itself, empty if it does. Call with a.mu held.
func (a *App) held(sid string) string {
	p := a.procs[sid]
	switch {
	case len(a.queue[sid]) == 0:
		return ""
	case p == nil:
		return lang.T("a conversa não está rodando")
	case p.busy:
		return ""
	case !p.limitedUntil.IsZero():
		return lang.T("o limite de uso acabou")
	}
	return p.hold
}

// queueReady tells if the next message can go. Call with a.mu held.
func (a *App) queueReady(p *proc, now time.Time) bool {
	return len(a.queue[p.sid]) > 0 && a.held(p.sid) == "" && !p.busy && len(p.pending) == 0 &&
		!p.ended.IsZero() && now.Sub(p.ended) > queueDelay && !a.working(p)
}

// holdAfter tells why the queue must wait for the user after a turn.
func holdAfter(ok, interrupted bool, answer string) string {
	switch {
	case interrupted:
		return lang.T("você interrompeu")
	case !ok:
		return lang.T("a última resposta terminou com erro")
	case strings.HasSuffix(strings.TrimRight(answer, " \n\t*_`)\""), "?"):
		return lang.T("a última resposta termina com uma pergunta")
	}
	return ""
}
