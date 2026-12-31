package app

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/stolato/maestro-ai/internal/lang"
)

// Draft is what the user typed in a file and did not save, kept for the next time the app opens.
type Draft struct {
	Dir    string `json:"dir"`
	Path   string `json:"path"`
	Before string `json:"before"` // the file when the user started to change it
	Text   string `json:"text"`
}

func draftsDir() string { return filepath.Join(configDir(), "drafts") }

func draftFile(dir, name string) string {
	sum := sha256.Sum256([]byte(dir + "\x00" + name))
	return filepath.Join(draftsDir(), hex.EncodeToString(sum[:])+".json")
}

// KeepDraft writes a draft to the disk. Files with passwords are refused: they must not have copies.
func (a *App) KeepDraft(d Draft) error {
	if secret(d.Path) {
		return lang.Error("o que é digitado neste arquivo não é guardado fora dele")
	}
	b, err := json.Marshal(d)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(draftsDir(), 0o700); err != nil {
		return err
	}
	file := draftFile(d.Dir, d.Path)
	if err := os.WriteFile(file+".new", b, 0o600); err != nil {
		return err
	}
	return os.Rename(file+".new", file)
}

// DropDraft forgets a draft: it was saved or discarded.
func (a *App) DropDraft(dir, name string) error {
	if err := os.Remove(draftFile(dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Drafts returns what was left without saving in a project.
func (a *App) Drafts(dir string) []Draft {
	out := []Draft{}
	files, _ := filepath.Glob(filepath.Join(draftsDir(), "*.json"))
	for _, f := range files {
		var d Draft
		if b, err := os.ReadFile(f); err == nil && json.Unmarshal(b, &d) == nil && d.Dir == dir {
			out = append(out, d)
		}
	}
	return out
}
