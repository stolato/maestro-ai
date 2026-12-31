package app

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/stolato/maestro-ai/internal/claude"
	"github.com/stolato/maestro-ai/internal/lang"
)

type App struct {
	ctx      context.Context
	mu       sync.Mutex
	version  string
	latest   release // on GitHub
	updating sync.Mutex
	project  string
	procs    map[string]*proc    // PM processes started by this app, by session id
	outside  map[string]external // sessions open in a terminal or IDE, by session id
	errs     map[string]string
	news     map[string]News      // answers not seen yet, by session id
	queue    map[string][]Queued  // messages to send when the PM finishes, by session id
	checks   map[string]*checking // the last check of each project
	usage    Usage

	focused    bool
	editing    bool // the user typed something in the editor that is not saved
	tallies    claude.Tallies
	caffeinate *exec.Cmd // used only by watch
	dock       string    // Dock badge, used only by watch
}

type external struct {
	SessionID string `json:"sessionId"`
	Status    string `json:"status"`
	StartedAt int64  `json:"startedAt"`
	Cwd       string `json:"cwd"`
}

// Request is a permission prompt or a question waiting for the user.
type Request struct {
	ID      string         `json:"id"`
	Tool    string         `json:"tool"`
	AgentID string         `json:"agentId"`
	Input   map[string]any `json:"input"`
}

type State struct {
	Owner   string         `json:"owner"` // app | outside | ""
	Busy    bool           `json:"busy"`
	Agents  []claude.Agent `json:"agents"`
	Pending []Request      `json:"pending"`
	Error   string         `json:"error"`
	Model   string         `json:"model"`
	Context int            `json:"context"` // tokens the PM sends on each request
	Cost    float64        `json:"cost"`
	Queue   []Queued       `json:"queue"`
	Held    string         `json:"held"`    // why the queue waits for the user
	Limited int64          `json:"limited"` // when the usage limit that stopped the PM resets, 0 if none
}

func NewApp() *App {
	// Loaded before the window exists: the page may call in before startup runs.
	useShellPath()
	a := &App{procs: map[string]*proc{}, outside: map[string]external{}, errs: map[string]string{}}
	if b, err := os.ReadFile(configFile()); err == nil {
		a.project = strings.TrimSpace(string(b))
	}
	lang.Set(a.Settings().Language)
	a.loadQueue()
	a.attach()
	return a
}

// configDir keeps the name from before the app was called Maestro: running PMs and old conversations point to it.
// It can be moved with CLAUDE_AGENTS_DIR, to run a development copy next to the real app.
func configDir() string {
	if dir := os.Getenv("CLAUDE_AGENTS_DIR"); dir != "" {
		return dir
	}
	dir, _ := os.UserConfigDir()
	return filepath.Join(dir, "claude-agents")
}

func configFile() string { return filepath.Join(configDir(), "project") }

// sessionDir looks in every project: a PM may still be working in one that is no longer on screen.
func (a *App) sessionDir(sid string) string {
	dir := claude.TranscriptDir(a.project)
	if found, _ := filepath.Glob(filepath.Join(filepath.Dir(dir), "*", sid)); len(found) > 0 {
		return found[0]
	}
	if p := a.procs[sid]; p != nil {
		dir = claude.TranscriptDir(p.project)
	}
	return filepath.Join(dir, sid)
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	go a.setupNotifications()
	go func() {
		for ctx.Err() == nil {
			a.refreshOutside()
			a.watch(time.Now())
			time.Sleep(3 * time.Second)
		}
	}()
	go func() {
		for ctx.Err() == nil {
			a.refreshUsage()
			time.Sleep(time.Minute)
		}
	}()
	go func() {
		for ctx.Err() == nil {
			if err := a.checkUpdate(latestReleaseURL); err != nil {
				log.Print("update: ", err)
			}
			time.Sleep(6 * time.Hour)
		}
	}()
}

// useShellPath: apps opened from Finder get a minimal PATH, without claude, go, flutter or node.
func useShellPath() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, _ := exec.CommandContext(ctx, os.Getenv("SHELL"), "-ilc", `printf '\n__PATH__%s\n' "$PATH"`).Output()
	if _, rest, ok := strings.Cut(string(out), "__PATH__"); ok {
		path, _, _ := strings.Cut(rest, "\n")
		os.Setenv("PATH", path)
	}
}

func (a *App) refreshOutside() error {
	out, err := exec.Command("claude", "agents", "--json").Output()
	if err != nil {
		return fmt.Errorf("claude agents --json: %w", err)
	}
	var list []external
	if err := json.Unmarshal(out, &list); err != nil {
		return err
	}
	m := map[string]external{}
	for _, s := range list {
		m[s.SessionID] = s
	}
	a.mu.Lock()
	a.outside = m
	a.mu.Unlock()
	return nil
}

func (a *App) Project() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.project
}

type SessionItem struct {
	claude.Session
	Status string `json:"status"` // waiting | news | running | ""
}

func (a *App) Sessions() []SessionItem {
	list := claude.ListSessions(claude.TranscriptDir(a.Project()), 20)
	a.mu.Lock()
	defer a.mu.Unlock()
	out := make([]SessionItem, len(list))
	for i, s := range list {
		out[i].Session = s
		p, news := a.procs[s.ID], a.news[s.ID]
		switch {
		case p != nil && len(p.pending) > 0:
			out[i].Status = "waiting"
		case p != nil && a.working(p):
			out[i].Status = "running"
		case !news.at.IsZero():
			out[i].Status = "news"
		}
	}
	return out
}

// Thread reads the PM conversation (agentID empty) or one subagent's.
func (a *App) Thread(sid, agentID string, offset int64) (claude.Thread, error) {
	path := filepath.Join(claude.TranscriptDir(a.Project()), sid)
	if agentID == "" {
		return claude.ReadThread(path+".jsonl", offset)
	}
	return claude.ReadThread(filepath.Join(path, "subagents", "agent-"+agentID+".jsonl"), offset)
}

func (a *App) State(sid string) State {
	a.mu.Lock()
	s := State{Pending: []Request{}, Error: a.errs[sid], Queue: append([]Queued{}, a.queue[sid]...), Held: a.held(sid)}
	var since time.Time
	if p := a.procs[sid]; p != nil {
		s.Owner, s.Busy, since = "app", p.busy, p.started
		s.Pending = append(s.Pending, p.pending...)
		if !p.limitedUntil.IsZero() {
			s.Limited = p.limitedUntil.UnixMilli()
		}
	} else if o, ok := a.outside[sid]; ok {
		s.Owner, s.Busy, since = "outside", o.Status == "busy", time.UnixMilli(o.StartedAt)
	}
	dir := a.sessionDir(sid)
	a.mu.Unlock()
	s.Agents = claude.ListAgents(dir, since)
	s.Cost, s.Context, s.Model = a.tallies.Read(dir + ".jsonl")
	for i, g := range s.Agents {
		s.Agents[i].Cost, s.Agents[i].Context, s.Agents[i].Model = a.tallies.Read(filepath.Join(dir, "subagents", "agent-"+g.ID+".jsonl"))
	}
	return s
}

func (a *App) shutdown(ctx context.Context) {
	a.releaseIdle()
	a.stopChecks()
	runtime.CleanupNotifications(ctx)
}
