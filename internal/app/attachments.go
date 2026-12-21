package app

import (
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"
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

// clipboardScript writes the clipboard to the file given as argument: a copied file is copied, a picture is saved
// as PNG. It prints what it did, or nothing when the clipboard holds neither.
const clipboardScript = `on run argv
	set target to item 1 of argv
	try
		set source to POSIX path of (the clipboard as «class furl»)
		do shell script "cp " & quoted form of source & " " & quoted form of target
		return "file:" & source
	end try
	try
		set png to the clipboard as «class PNGf»
	on error
		return ""
	end try
	set f to open for access (POSIX file target) with write permission
	set eof f to 0
	write png to f
	close access f
	return "image:"
end run`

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
	out, err := exec.Command("osascript", "-e", clipboardScript, tmp.Name()).Output()
	kind, source, _ := strings.Cut(strings.TrimSpace(string(out)), ":")
	if err != nil || kind == "" {
		return "", err
	}
	name := "print.png"
	if kind == "file" {
		name = filepath.Base(source)
	}
	if st, err := os.Stat(tmp.Name()); err != nil || st.Size() > 20<<20 {
		return "", fmt.Errorf("%q passa de 20 MB", name)
	}
	final, err := os.CreateTemp(attachmentsDir(), time.Now().Format("20060102-150405")+"-*-"+unsafeName.ReplaceAllString(name, "-"))
	if err != nil {
		return "", err
	}
	final.Close()
	return final.Name(), os.Rename(tmp.Name(), final.Name())
}
