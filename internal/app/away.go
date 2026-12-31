package app

import (
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/stolato/maestro-ai/internal/claude"
	"github.com/stolato/maestro-ai/internal/lang"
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

// watch runs every few seconds: keeps the computer awake while there is work, and goes on after a usage limit.
func (a *App) watch(now time.Time) {
	auto := a.Settings().AutoResume
	var resume []*proc
	var next []string
	var check []*proc
	awake := false
	workers, waiting := 0, 0
	a.mu.Lock()
	for _, p := range a.procs {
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
			resume = append(resume, p)
		} else if a.queueReady(p, now) {
			next = append(next, p.sid)
		} else if p.unchecked && !working && len(p.pending) == 0 && now.Sub(p.ended) > queueDelay {
			p.unchecked = false
			check = append(check, p)
		}
	}
	for _, c := range a.checks {
		awake = awake || c.Status == "running"
	}
	a.mu.Unlock()
	a.keepAwake(awake)
	a.setDock(badge(workers, waiting))
	for _, sid := range next {
		if err := a.SendQueued(sid); err != nil {
			log.Print("queue: ", err)
		}
	}
	for _, p := range check {
		a.checkAfter(p)
	}
	for _, p := range resume {
		if err := a.Send(p.sid, lang.T(resumeMessage)); err == nil {
			a.notify(p, lang.T("Limite resetado"), boss(p.project)+lang.T(" voltou a trabalhar."))
		}
	}
}

// keepAwake only prevents idle sleep (on the Mac, of the screen too): closing the lid still sleeps. The helper ends with the app, even after a crash.
func (a *App) keepAwake(on bool) {
	if on && a.caffeinate == nil {
		cmd := awakeCommand(os.Getpid())
		if cmd.Start() == nil {
			a.caffeinate = cmd
		}
	} else if !on && a.caffeinate != nil {
		stopAwake(a.caffeinate)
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
