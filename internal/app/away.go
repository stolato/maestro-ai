package app

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"time"

	"github.com/stolato/maestro-ai/internal/claude"
)

const resumeMessage = "O limite de uso resetou. Continue de onde parou, incluindo o trabalho de agentes que pararam no meio."

var limitText = regexp.MustCompile(`(?i)\b(hit|reached)\b.*\blimit\b`)

// working tells if the PM or an agent is doing something, as opposed to waiting for the user. Call with a.mu held.
func (a *App) working(p *proc) bool { return a.workers(p) > 0 }

// workers counts who is at work, as the sidebar shows them running: the PM and each agent. Call with a.mu held.
func (a *App) workers(p *proc) int {
	waiting := map[string]bool{}
	for _, r := range p.pending {
		waiting[r.AgentID] = true
	}
	n := 0
	for _, g := range claude.ListAgents(a.sessionDir(p.sid), p.started) {
		if g.Status == "running" && !waiting[g.ID] {
			n++
		}
	}
	if p.busy && len(p.pending) == 0 {
		n++
	}
	return n
}

// watch runs every few seconds: keeps the Mac awake while there is work, and goes on after a usage limit.
func (a *App) watch(now time.Time) {
	auto := a.Settings().AutoResume
	var resume []string
	awake := false
	workers, waiting := 0, 0
	a.mu.Lock()
	for sid, p := range a.procs {
		if !p.live {
			continue
		}
		n := a.workers(p)
		workers += n
		waiting += len(p.pending)
		working := n > 0
		awake = awake || working || (auto && !p.limitedUntil.IsZero())
		// One minute late, so the limit has really reset.
		if auto && !working && len(p.pending) == 0 && !p.limitedUntil.IsZero() && now.After(p.limitedUntil.Add(time.Minute)) {
			resume = append(resume, sid)
		}
	}
	a.mu.Unlock()
	a.keepAwake(awake)
	a.setDock(badge(workers, waiting))
	for _, sid := range resume {
		if err := a.Send(sid, resumeMessage); err == nil {
			a.notify(sid, "Limite resetado", a.boss()+" voltou a trabalhar.")
		}
	}
}

// keepAwake only prevents idle sleep: closing the lid still sleeps. -w ends it with the app, even after a crash.
func (a *App) keepAwake(on bool) {
	if on && a.caffeinate == nil {
		cmd := exec.Command("caffeinate", "-i", "-w", fmt.Sprint(os.Getpid()))
		if cmd.Start() == nil {
			a.caffeinate = cmd
		}
	} else if !on && a.caffeinate != nil {
		a.caffeinate.Process.Kill()
		a.caffeinate.Wait()
		a.caffeinate = nil
	}
}

type Away struct {
	Finished []claude.Agent `json:"finished"`
	Commits  []string       `json:"commits"`
}

// Since tells what happened in a conversation and in the project after a moment.
func (a *App) Since(sid string, ms int64) Away {
	out := Away{Finished: []claude.Agent{}, Commits: []string{}}
	for _, g := range a.State(sid).Agents {
		if g.Status == "done" && g.Updated > ms {
			out.Finished = append(out.Finished, g)
		}
	}
	log, _ := a.git("log", "--format=%s", fmt.Sprintf("--since=@%d", ms/1000))
	if s := strings.TrimSpace(string(log)); s != "" {
		out.Commits = strings.Split(s, "\n")
	}
	return out
}
