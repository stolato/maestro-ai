package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/stolato/maestro-ai/internal/lang"
)

// Plugin is what Claude Code installs to get new skills. It may also bring agents, MCP servers and hooks.
type Plugin struct {
	ID        string `json:"id"` // name@store
	Name      string `json:"name"`
	Text      string `json:"text"`
	Store     string `json:"store"`
	Source    string `json:"source"` // where its code comes from, empty when it is the store itself
	Installs  int    `json:"installs"`
	Installed bool   `json:"installed"`
	Scope     string `json:"scope"` // of an installed one: user is every project; local and project are only the open one
	Version   string `json:"version"`
	Latest    string `json:"latest"` // of an installed one, empty when it could not be found out
}

// Store is a marketplace the user added to Claude Code.
type Store struct {
	Name   string `json:"name"`
	Source string `json:"source"`
}

type Market struct {
	Plugins []Plugin `json:"plugins"`
	Stores  []Store  `json:"stores"`
}

const officialStore = "claude-plugins-official"

// Claude Code locks the files that changes share, so several run at once. Not too many: each is a program and a download.
var pluginSlots = make(chan struct{}, 4)

var pluginID = regexp.MustCompile(`^\w[\w.-]*@\w[\w.-]*$`)

// runPlugin runs claude plugin in the home folder, so the project on screen does not change what it answers.
func runPlugin(args ...string) ([]byte, error) {
	home, _ := os.UserHomeDir()
	return runPluginIn(home, args...)
}

func runPluginIn(dir string, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "claude", append([]string{"plugin"}, args...)...)
	cmd.Dir = dir
	cmd.WaitDelay = 5 * time.Second // git may outlive claude
	var fault bytes.Buffer
	cmd.Stderr = &fault
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return nil, lang.Error("o Claude Code demorou demais para responder")
	}
	if err != nil {
		return nil, pluginFault(out, fault.String(), err)
	}
	return out, nil
}

// pluginFault prefers the message of the result line, then what was printed for people.
func pluginFault(out []byte, printed string, err error) error {
	var r struct {
		Message string `json:"message"`
	}
	lines := bytes.Split(bytes.TrimSpace(out), []byte("\n"))
	json.Unmarshal(lines[len(lines)-1], &r)
	if text := cmp.Or(r.Message, strings.TrimSpace(printed)); text != "" {
		return errors.New(text)
	}
	return err
}

// Market lists the plugins of every store and the installed ones, the official store first.
func (a *App) Market() (Market, error) {
	list, err := runPlugin("list", "--json", "--available")
	if err != nil {
		return Market{}, fmt.Errorf(lang.T("não consegui ler o catálogo: %w"), err)
	}
	stores, err := runPlugin("marketplace", "list", "--json")
	if err != nil {
		return Market{}, fmt.Errorf(lang.T("não consegui ler o catálogo: %w"), err)
	}
	project, err := filepath.EvalSymlinks(a.Project()) // as Claude Code writes it
	if err != nil {
		project = a.Project()
	}
	m, err := parseMarket(list, stores, project)
	if err != nil {
		return m, err
	}
	setLatest(m.Plugins, stores)
	return m, nil
}

// CheckUpdates brings the lists of the stores up to date. Nothing is installed.
func (a *App) CheckUpdates() error {
	out, err := runPlugin("marketplace", "list", "--json")
	if err != nil {
		return err
	}
	var stores []Store
	if err := json.Unmarshal(out, &stores); err != nil {
		return err
	}
	// The open directory is not in the list, but is updated like the others.
	if _, err := os.Stat(directoryFile()); err == nil && !slices.ContainsFunc(stores, func(s Store) bool { return s.Name == openDirectory }) {
		stores = append(stores, Store{Name: openDirectory})
	}
	faults := make([]error, len(stores))
	var wait sync.WaitGroup
	for i, s := range stores {
		wait.Go(func() {
			if err := refreshStore(s.Name); err != nil {
				faults[i] = fmt.Errorf("%s: %w", s.Name, err)
			}
		})
	}
	wait.Wait()
	return errors.Join(faults...)
}

func refreshStore(name string) error {
	pluginSlots <- struct{}{}
	defer func() { <-pluginSlots }()
	_, err := runPlugin("marketplace", "update", name, "--json")
	return err
}

func parseMarket(list, stores []byte, project string) (Market, error) {
	var d struct {
		Installed []struct {
			ID, Version, Scope, InstallPath, ProjectPath string
		}
		Available []struct {
			PluginID, Name, Description, MarketplaceName, Version string
			InstallCount                                          int
			Source                                                json.RawMessage
		}
	}
	if err := json.Unmarshal(list, &d); err != nil {
		return Market{}, fmt.Errorf(lang.T("não consegui ler o catálogo: %w"), err)
	}
	var s []struct{ Name, Repo, URL, Path string }
	if err := json.Unmarshal(stores, &s); err != nil {
		return Market{}, fmt.Errorf(lang.T("não consegui ler o catálogo: %w"), err)
	}
	m := Market{Plugins: []Plugin{}, Stores: []Store{}}
	for _, x := range s {
		m.Stores = append(m.Stores, Store{x.Name, cmp.Or(x.Repo, x.URL, x.Path)})
	}
	here := map[string]bool{}
	for _, x := range d.Installed {
		name, store, _ := strings.Cut(x.ID, "@")
		// The built-in ones cannot be removed.
		if store == "builtin" || x.Scope != "user" && (!projectScope(x.Scope) || x.ProjectPath != project) {
			continue
		}
		here[x.ID] = true
		m.Plugins = append(m.Plugins, Plugin{ID: x.ID, Name: name, Text: pluginText(x.InstallPath), Store: store, Installed: true, Scope: x.Scope, Version: x.Version})
	}
	for _, x := range d.Available {
		if here[x.PluginID] {
			continue
		}
		m.Plugins = append(m.Plugins, Plugin{ID: x.PluginID, Name: x.Name, Text: x.Description, Store: x.MarketplaceName, Source: pluginSource(x.Source), Installs: x.InstallCount, Version: x.Version})
	}
	rank := func(p Plugin) int {
		if p.Store == officialStore {
			return 0
		}
		return 1
	}
	// Stable: the other stores keep the order they chose.
	slices.SortStableFunc(m.Plugins, func(x, y Plugin) int {
		return cmp.Or(cmp.Compare(rank(x), rank(y)), cmp.Compare(y.Installs, x.Installs))
	})
	return m, nil
}

// pluginText reads the description of an installed plugin: the list does not give it.
func pluginText(dir string) string {
	var d struct {
		Description string `json:"description"`
	}
	b, _ := os.ReadFile(filepath.Join(dir, ".claude-plugin", "plugin.json"))
	json.Unmarshal(b, &d)
	return d.Description
}

// pluginSource gives the repository of a plugin. A text instead of an object is a folder of the store.
func pluginSource(raw json.RawMessage) string {
	var s struct{ URL, Repo, Package string }
	if json.Unmarshal(raw, &s) != nil {
		return ""
	}
	return cmp.Or(s.URL, s.Repo, s.Package)
}

func projectScope(scope string) bool { return scope == "local" || scope == "project" }

// changePlugin runs a command on an installed plugin, where it is installed.
func (a *App) changePlugin(command, id, scope string) ([]byte, error) {
	if !pluginID.MatchString(id) || scope != "user" && !projectScope(scope) {
		return nil, lang.Error("plugin inválido")
	}
	pluginSlots <- struct{}{}
	defer func() { <-pluginSlots }()
	args := []string{command, id, "--scope", scope, "--json"}
	if scope == "user" {
		return runPlugin(args...)
	}
	return runPluginIn(a.Project(), args...)
}

// InstallPlugin installs for every project. Without --yes: one that runs a command of its own to install is refused, with the reason.
func (a *App) InstallPlugin(id string) error {
	_, err := a.changePlugin("install", id, "user")
	return err
}

func (a *App) RemovePlugin(id, scope string) error {
	_, err := a.changePlugin("uninstall", id, scope)
	return err
}

// UpdatePlugin gives the new version, empty when it was already the latest.
func (a *App) UpdatePlugin(id, scope string) (string, error) {
	if !pluginID.MatchString(id) {
		return "", lang.Error("plugin inválido")
	}
	_, store, _ := strings.Cut(id, "@")
	if err := refreshStore(store); err != nil {
		return "", err
	}
	out, err := a.changePlugin("update", id, scope)
	if err != nil {
		return "", err
	}
	return updatedTo(out), nil
}

func updatedTo(out []byte) string {
	var r struct{ OldVersion, NewVersion string }
	json.Unmarshal(out, &r)
	if r.NewVersion == r.OldVersion {
		return ""
	}
	return r.NewVersion
}

// AddStore takes what Claude Code does: owner/repo of GitHub, an address or a folder.
func (a *App) AddStore(source string) error {
	source = strings.TrimSpace(source)
	if source == "" || strings.HasPrefix(source, "-") {
		return lang.Error("escreva o repositório da loja, como dono/repositório")
	}
	_, err := runPlugin("marketplace", "add", source, "--json")
	return err
}

// RemoveStore also uninstalls the plugins that came from it: Claude Code does it.
func (a *App) RemoveStore(name string) error {
	if !pluginID.MatchString("x@" + name) {
		return lang.Error("loja inválida")
	}
	_, err := runPlugin("marketplace", "remove", name, "--json")
	return err
}
