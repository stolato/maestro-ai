package app

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/stolato/maestro-ai/internal/lang"
)

var unsafeName = regexp.MustCompile(`[^\pL\pN._-]+`)

// attachmentsDir is outside the project so prints never end up in a commit. No spaces in the path: agents paste it in commands.
// shortcut: old files are never removed, clean by age if the folder grows too much.
func attachmentsDir() string {
	dir, _ := os.UserCacheDir()
	return filepath.Join(dir, "claude-agents", "attachments")
}

// SaveAttachment stores a pasted, dropped or chosen file and returns its path.
func (a *App) SaveAttachment(name, contentBase64 string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(contentBase64)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(attachmentsDir(), 0o700); err != nil {
		return "", err
	}
	name = unsafeName.ReplaceAllString(filepath.Base(name), "-")
	f, err := os.CreateTemp(attachmentsDir(), time.Now().Format("20060102-150405")+"-*-"+name)
	if err != nil {
		return "", err
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), f.Close()
}

// PasteClipboard attaches what the window could not read from the clipboard itself; empty when there is nothing.
func (a *App) PasteClipboard() (string, error) {
	if err := os.MkdirAll(attachmentsDir(), 0o700); err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp(attachmentsDir(), ".paste-*")
	if err != nil {
		return "", err
	}
	tmp.Close()
	defer os.Remove(tmp.Name())
	kind, source, err := readClipboard(tmp.Name())
	if err != nil || kind == "" {
		return "", err
	}
	name := "print.png"
	if kind == "file" {
		name = filepath.Base(source)
	}
	if st, err := os.Stat(tmp.Name()); err != nil || st.Size() > 20<<20 {
		return "", fmt.Errorf(lang.T("%q passa de 20 MB"), name)
	}
	final, err := os.CreateTemp(attachmentsDir(), time.Now().Format("20060102-150405")+"-*-"+unsafeName.ReplaceAllString(name, "-"))
	if err != nil {
		return "", err
	}
	final.Close()
	return final.Name(), os.Rename(tmp.Name(), final.Name())
}
