package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/stolato/maestro-ai/internal/lang"
)

type Settings struct {
	Model      string `json:"model"`      // of the PM, empty for the CLI default
	AutoResume bool   `json:"autoResume"` // go on by itself when the usage limit resets
	Permission string `json:"permission"` // what the PM and its agents do without asking, empty for auto
	Language   string `json:"language"`   // the one the page shows, for what is said before it loads
}

type AgentModel struct {
	Name  string `json:"name"`
	Model string `json:"model"` // empty: same as the PM
}

// Aliases, so agents follow new versions without editing anything.
var models = []string{"", "opus", "sonnet", "haiku", "fable"}

// permissions are modes of Claude Code. The ones that never ask are left out on purpose: here the user can always answer.
var permissions = []string{"", "acceptEdits", "default"}

func (s Settings) permissionMode() string {
	if !slices.Contains(permissions, s.Permission) || s.Permission == "" {
		return "auto"
	}
	return s.Permission
}

func settingsFile() string { return filepath.Join(configDir(), "settings.json") }

func (a *App) Settings() Settings {
	var s Settings
	if b, err := os.ReadFile(settingsFile()); err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

// SetLanguage is called by the page when it loads: it knows the choice of the user and the language of the system.
func (a *App) SetLanguage(code string) error {
	lang.Set(code)
	s := a.Settings()
	if s.Language == code {
		return nil
	}
	s.Language = code
	return a.SaveSettings(s)
}

// SaveSettings also switches the PMs already running to the chosen model and permissions.
func (a *App) SaveSettings(s Settings) error {
	if !slices.Contains(models, s.Model) {
		return fmt.Errorf(lang.T("modelo desconhecido: %s"), s.Model)
	}
	if !slices.Contains(permissions, s.Permission) {
		return fmt.Errorf(lang.T("modo de permissão desconhecido: %s"), s.Permission)
	}
	before := a.Settings()
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(settingsFile(), b, 0o600); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, p := range a.procs {
		if mode := s.permissionMode(); mode != before.permissionMode() {
			if err := p.control(map[string]any{"subtype": "set_permission_mode", "mode": mode}); err != nil {
				return err
			}
		}
		if s.Model == before.Model {
			continue
		}
		if s.Model == "" {
			p.stale = true // there is no "default" to switch to: applies on the next start
		} else if err := p.control(map[string]any{"subtype": "set_model", "model": s.Model}); err != nil {
			return err
		}
	}
	return nil
}

var (
	frontmatter = regexp.MustCompile(`(?s)\A---\r?\n(.*?\n)---\r?\n`)
	modelLine   = regexp.MustCompile(`(?m)^model:[ \t]*(.*?)[ \t]*\r?\n`)
)

func (a *App) AgentModels() []AgentModel { return agentModels(a.Project()) }

func agentModels(project string) []AgentModel {
	out := []AgentModel{}
	files, _ := filepath.Glob(filepath.Join(project, ".claude", "agents", "*.md"))
	for _, f := range files {
		b, err := os.ReadFile(f)
		head := frontmatter.FindSubmatch(b)
		if err != nil || head == nil {
			continue
		}
		g := AgentModel{Name: strings.TrimSuffix(filepath.Base(f), ".md")}
		if m := modelLine.FindSubmatch(head[1]); m != nil && string(m[1]) != "inherit" {
			g.Model = string(m[1])
		}
		out = append(out, g)
	}
	return out
}

// setModel changes only the model line of an agent file.
func setModel(file, model string) (string, error) {
	loc := frontmatter.FindStringSubmatchIndex(file)
	if loc == nil {
		return "", lang.Error("o arquivo do agente não tem cabeçalho")
	}
	head := modelLine.ReplaceAllString(file[loc[2]:loc[3]], "")
	if model != "" {
		eol := "\n"
		if strings.HasSuffix(head, "\r\n") {
			eol = "\r\n"
		}
		head += "model: " + model + eol
	}
	return file[:loc[2]] + head + file[loc[3]:], nil
}

// SetAgentModel edits .claude/agents/<name>.md, the only project file this app ever writes.
func (a *App) SetAgentModel(name, model string) error {
	if !slices.Contains(models, model) {
		return fmt.Errorf(lang.T("modelo desconhecido: %s"), model)
	}
	root, err := os.OpenRoot(a.Project())
	if err != nil {
		return err
	}
	defer root.Close()
	file := path.Join(".claude/agents", name+".md")
	b, err := root.ReadFile(file)
	if err != nil {
		return err
	}
	text, err := setModel(string(b), model)
	if err != nil {
		return err
	}
	return root.WriteFile(file, []byte(text), 0o644)
}

// boss is what the main conversation is called: without agents there is nobody to manage.
func boss(project string) string {
	if len(agentModels(project)) == 0 {
		return "Claude"
	}
	return "PM"
}

// agentsChanged tells if agents or skills were created, edited, installed or removed, by anyone, after a moment.
// Claude Code only reads them when it starts.
func agentsChanged(project string, since time.Time) bool {
	dir := filepath.Join(project, ".claude", "agents")
	files, _ := filepath.Glob(filepath.Join(dir, "*.md"))
	for _, f := range append(files, dir, filepath.Join(claudeDir(), "plugins", "installed_plugins.json")) {
		if st, err := os.Stat(f); err == nil && st.ModTime().After(since) {
			return true
		}
	}
	return false
}

// restartIfStale ends an idle PM started with old settings or agents; the caller starts it again. Call with a.mu held.
func (a *App) restartIfStale(p *proc) bool {
	if !(p.stale || agentsChanged(p.project, p.started)) || a.working(p) || !p.live || len(p.pending) > 0 {
		return false
	}
	p.stopped = true
	syscall.Kill(p.pid, syscall.SIGTERM)
	for end := time.Now().Add(5 * time.Second); a.procs[p.sid] == p && time.Now().Before(end); {
		a.mu.Unlock() // follow needs the lock to clean up
		time.Sleep(50 * time.Millisecond)
		a.mu.Lock()
	}
	return a.procs[p.sid] != p
}
