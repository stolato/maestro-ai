package app

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/stolato/maestro-ai/internal/claude"
	"github.com/stolato/maestro-ai/internal/lang"
)

// One window shows one project at a time. The PMs of the others go on working, and the page shows how they are.

const maxRecent = 12

type Project struct {
	Dir    string `json:"dir"`
	Status string `json:"status"` // waiting | news | running | ""
	SID    string `json:"sid"`    // the conversation behind the status, except running
	Count  int    `json:"count"`  // conversations in the inbox
	Parent string `json:"parent"` // the project of a task, empty when it is not one
}

func recentFile() string { return filepath.Join(configDir(), "projects") }

// known lists the project on screen, the recent ones and those with a PM. Call with a.mu held.
func (a *App) known() []string {
	b, _ := os.ReadFile(recentFile())
	var busy []string
	for _, p := range a.procs {
		busy = append(busy, p.project)
	}
	out := []string{}
	for _, q := range a.queue {
		busy = append(busy, q[0].Project)
	}
	slices.Sort(busy)
	for _, t := range readTasks() {
		busy = append(busy, t.Project, t.Dir)
	}
	for _, dir := range slices.Concat([]string{a.project}, strings.Split(string(b), "\n"), busy) {
		if st, err := os.Stat(dir); dir != "" && !slices.Contains(out, dir) && err == nil && st.IsDir() {
			out = append(out, dir)
		}
	}
	return out
}

// Projects tells how each project is. The answers in sid, the conversation on screen, count as seen.
func (a *App) Projects(sid string) []Project {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.news, sid)
	out, inbox, parent := []Project{}, a.waiting(), map[string]string{}
	for _, t := range readTasks() {
		parent[t.Dir] = t.Project
	}
	for _, dir := range a.known() {
		g := Project{Dir: dir, Parent: parent[dir]}
		for id, p := range a.procs {
			if p.project == dir && len(p.pending) > 0 {
				g.Status, g.SID = "waiting", id
			} else if p.project == dir && g.Status == "" && a.working(p) {
				g.Status = "running"
			}
		}
		for id, n := range a.news {
			if n.project == dir && g.Status != "waiting" {
				g.Status, g.SID = "news", id
			}
		}
		for _, x := range inbox {
			if x.Project == dir {
				g.Count++
			}
		}
		out = append(out, g)
	}
	return out
}

// OpenProject changes to a project already used in the app; others come from PickProject.
func (a *App) OpenProject(dir string) error {
	a.mu.Lock()
	ok := slices.Contains(a.known(), dir)
	a.mu.Unlock()
	if !ok {
		return errors.New(lang.T("a pasta do projeto não foi encontrada: ") + dir)
	}
	return a.setProject(dir)
}

func (a *App) PickProject() (string, error) {
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: lang.T("Pasta do projeto")})
	if err != nil || dir == "" {
		return a.Project(), err
	}
	return a.admit(dir, func() bool {
		answer, err := runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{
			Type: runtime.QuestionDialog, Title: lang.T("Você confia nesta pasta?"),
			Message: dir + lang.T("\n\nAo abrir, o git e o Claude Code podem rodar comandos definidos dentro dela. Só continue se conhecer a origem do projeto."),
			Buttons: []string{lang.T("Confiar e abrir"), lang.T("Cancelar")}, DefaultButton: lang.T("Cancelar"), CancelButton: lang.T("Cancelar"),
		})
		return err == nil && (answer == lang.T("Confiar e abrir") || answer == "Yes") // Linux has its own buttons
	})
}

// admit is the only way in for a folder not used here before, and nothing may run in it until trust says yes: its
// .git/config and .claude/settings.json can name commands, and claude -p never asks about them as the terminal does.
func (a *App) admit(dir string, trust func() bool) (string, error) {
	a.mu.Lock()
	used := slices.Contains(a.known(), dir)
	a.mu.Unlock()
	if !used && !trust() {
		return a.Project(), nil
	}
	return dir, a.setProject(dir)
}

func (a *App) setProject(dir string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	recent := a.known() // before the change, so the project being left is kept
	a.project = dir
	// The tasks have their own list, and must not push the projects out of this one.
	recent = slices.Insert(slices.DeleteFunc(recent, func(d string) bool { _, task := taskAt(d); return d == dir || task }), 0, dir)
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(recentFile(), []byte(strings.Join(recent[:min(maxRecent, len(recent))], "\n")), 0o600); err != nil {
		return err
	}
	return os.WriteFile(configFile(), []byte(dir), 0o600)
}

// OtherSessions lists the latest conversations of the projects not on screen, by project.
func (a *App) OtherSessions() map[string][]claude.Session {
	a.mu.Lock()
	dirs, project := a.known(), a.project
	a.mu.Unlock()
	out := map[string][]claude.Session{}
	for _, dir := range dirs {
		if dir != project {
			out[dir] = claude.ListSessions(claude.TranscriptDir(dir), 8)
		}
	}
	return out
}
