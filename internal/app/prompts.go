package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/stolato/maestro-ai/internal/lang"
)

// Prompt is a message the user saved, called by typing / and its name.
type Prompt struct {
	Name    string `json:"name"`
	Text    string `json:"text"`
	Project string `json:"project"` // empty: in all projects
}

func promptsFile() string { return filepath.Join(configDir(), "prompts.json") }

func (a *App) Prompts() ([]Prompt, error) {
	list := []Prompt{}
	b, err := os.ReadFile(promptsFile())
	if errors.Is(err, os.ErrNotExist) {
		return list, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &list)
	}
	if err != nil {
		return nil, fmt.Errorf(lang.T("não consegui ler os prompts salvos: %w"), err)
	}
	return list, nil
}

// SavePrompts replaces the whole list, of all projects.
func (a *App) SavePrompts(list []Prompt) error {
	seen := map[[2]string]bool{}
	for _, p := range list {
		key := [2]string{p.Project, strings.ToLower(p.Name)}
		switch {
		case p.Name == "" || strings.ContainsFunc(p.Name, unicode.IsSpace) || strings.Contains(p.Name, "/"):
			return lang.Error("o nome não pode ter espaço nem barra")
		case strings.TrimSpace(p.Text) == "":
			return lang.Error("escreva o texto do prompt")
		case seen[key]:
			return fmt.Errorf(lang.T("já existe um prompt chamado /%s"), p.Name)
		}
		seen[key] = true
	}
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(configDir(), 0o700); err != nil {
		return err
	}
	// Written aside first: a full disk must not lose what was saved.
	if err := os.WriteFile(promptsFile()+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(promptsFile()+".new", promptsFile())
}
