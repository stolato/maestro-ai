package app

import (
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Claude Code only tells the version of what is not installed. So the latest one is read from where it looks too.

const openDirectory = "anthropic-plugin-directory"

var rawGitHub = "https://raw.githubusercontent.com"

// entry is a plugin in the list of a store.
type entry struct {
	Name, Version string
	Source        json.RawMessage
}

// setLatest fills the latest version of the installed plugins, as of the last time the stores were updated.
func setLatest(plugins []Plugin, stores []byte) {
	var s []struct{ Name, InstallLocation string }
	json.Unmarshal(stores, &s)
	folders := map[string]string{}
	for _, x := range s {
		folders[x.Name] = x.InstallLocation
	}
	lists := map[string]map[string]entry{}
	var directory map[string]string
	var wait sync.WaitGroup
	for i := range plugins {
		p := &plugins[i]
		if !p.Installed {
			continue
		}
		if p.Store == openDirectory {
			if directory == nil {
				b, _ := os.ReadFile(directoryFile())
				directory = directoryVersions(b)
			}
			p.Latest = directory[p.Name]
			continue
		}
		folder := folders[p.Store]
		if folder == "" {
			continue
		}
		if lists[p.Store] == nil {
			lists[p.Store] = storeEntries(folder)
		}
		if e, ok := lists[p.Store][p.Name]; ok {
			wait.Go(func() { p.Latest = latestVersion(folder, e) })
		}
	}
	wait.Wait()
}

func claudeDir() string {
	home, _ := os.UserHomeDir()
	return cmp.Or(os.Getenv("CLAUDE_CONFIG_DIR"), filepath.Join(home, ".claude"))
}

func directoryFile() string {
	return filepath.Join(claudeDir(), "plugins", "plugin-directory-cache-v2.json")
}

func storeEntries(folder string) map[string]entry {
	var d struct{ Plugins []entry }
	b, _ := os.ReadFile(filepath.Join(folder, ".claude-plugin", "marketplace.json"))
	json.Unmarshal(b, &d)
	entries := map[string]entry{}
	for _, e := range d.Plugins {
		entries[e.Name] = e
	}
	return entries
}

// directoryVersions reads the copy Claude Code keeps of the open directory. There, a version ends with the commit.
func directoryVersions(b []byte) map[string]string {
	var d struct {
		EntryNames map[string]string // by the id of the listing
		Listings   []struct {
			ID      string
			Release struct{ Version string }
			Source  struct {
				Repository struct {
					Commit string `json:"reviewed_commit"`
				}
			}
		}
	}
	json.Unmarshal(b, &d)
	versions := map[string]string{}
	for _, x := range d.Listings {
		name, commit := d.EntryNames[x.ID], x.Source.Repository.Commit
		if name == "" || len(commit) < 12 {
			continue
		}
		versions[name] = strings.TrimPrefix(x.Release.Version+"-"+commit[:12], "-")
	}
	return versions
}

// latestVersion follows Claude Code: what plugin.json says, then the list of the store, then the commit.
func latestVersion(folder string, e entry) string {
	var path string
	if json.Unmarshal(e.Source, &path) == nil {
		b, err := os.ReadFile(filepath.Join(folder, path, ".claude-plugin", "plugin.json"))
		if err != nil {
			return e.Version
		}
		return cmp.Or(versionIn(b), e.Version)
	}
	var s struct{ URL, Repo, Path, Ref, SHA string }
	json.Unmarshal(e.Source, &s)
	repo, ok := strings.CutPrefix(s.URL, "https://github.com/")
	if !ok {
		repo = s.Repo
	}
	if repo == "" {
		return e.Version
	}
	address, err := url.JoinPath(rawGitHub, strings.TrimSuffix(strings.Trim(repo, "/"), ".git"), cmp.Or(s.SHA, s.Ref, "HEAD"), s.Path, ".claude-plugin", "plugin.json")
	if err != nil {
		return e.Version
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", address, nil)
	if err != nil {
		return e.Version
	}
	res, err := httpClient.Do(req)
	if err != nil {
		return e.Version
	}
	defer res.Body.Close()
	var d struct{ Version string }
	if res.StatusCode != http.StatusOK || json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(&d) != nil {
		return e.Version
	}
	if version := cmp.Or(d.Version, e.Version); version != "" || len(s.SHA) < 12 {
		return version
	}
	return s.SHA[:12]
}

func versionIn(b []byte) string {
	var d struct{ Version string }
	json.Unmarshal(b, &d)
	return d.Version
}
