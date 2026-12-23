package app

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path"
	"slices"
	"strings"
)

// The files of the project can be read in the app, never changed: the agents and the user's editor do that.

type FileView struct {
	Lines   [][]DiffPart `json:"lines"`
	Updated int64        `json:"updated"`
	Cut     bool         `json:"cut"` // only the start of a very large file is shown
}

// Files lists the project's files, leaving out what git ignores and what usually holds secrets.
func (a *App) Files() []string {
	project := a.Project()
	out := []string{}
	list, err := gitIn(project, "ls-files", "-co", "--exclude-standard", "-z")
	if err != nil {
		return out
	}
	deleted, _ := gitIn(project, "ls-files", "-d", "-z")
	gone := map[string]bool{}
	for _, p := range strings.Split(string(deleted), "\x00") {
		gone[p] = true
	}
	for _, p := range strings.Split(string(list), "\x00") {
		if p != "" && !gone[p] && !secret(p) {
			out = append(out, p)
		}
	}
	slices.Sort(out)
	return slices.Compact(out) // a file with a merge conflict is listed once per version
}

// secret tells by its name if a file usually holds passwords or keys.
func secret(name string) bool {
	base := strings.ToLower(path.Base(name))
	switch path.Ext(base) {
	case ".example", ".sample", ".template", ".dist":
		return false
	case ".env", ".pem", ".key", ".p8", ".p12", ".pfx", ".jks", ".keystore", ".kdbx":
		return true
	}
	switch base {
	case ".envrc", ".npmrc", ".netrc", ".pypirc", ".git-credentials", "credentials", "credentials.json", "id_rsa", "id_dsa", "id_ecdsa", "id_ed25519":
		return true
	}
	return strings.HasPrefix(base, ".env.")
}

// ReadFile returns a file listed by Files, with colors. Lines is null when the file is still the one from since.
func (a *App) ReadFile(name string, since int64) (*FileView, error) {
	if secret(name) {
		return nil, errors.New("este arquivo pode ter senhas ou chaves e não é mostrado aqui")
	}
	project := a.Project()
	if listed, err := gitIn(project, "ls-files", "-co", "--exclude-standard", "-z", "--", name); err != nil || !slices.Contains(strings.Split(string(listed), "\x00"), name) {
		return nil, errors.New("arquivo não encontrado no projeto: " + name)
	}
	root, err := os.OpenRoot(project)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	// Not a link either: it could lead to a file that is not shown.
	st, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, errors.New("só arquivos comuns podem ser abertos, não links ou pastas")
	}
	view := &FileView{Updated: st.ModTime().UnixMilli()}
	if view.Updated == since {
		return view, nil
	}
	f, err := root.Open(name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	src, err := io.ReadAll(io.LimitReader(f, maxColored+1))
	if err != nil {
		return nil, err
	}
	if bytes.IndexByte(src[:min(len(src), 8000)], 0) >= 0 {
		return nil, errors.New("arquivo binário: não há texto para mostrar")
	}
	if len(src) > maxColored {
		view.Cut = true
		src = src[:maxColored]
		if end := bytes.LastIndexByte(src, '\n'); end > 0 {
			src = src[:end]
		}
	}
	src = bytes.ToValidUTF8(src, []byte("\uFFFD"))
	view.Lines = [][]DiffPart{}
	if len(src) == 0 {
		return view, nil
	}
	colored := colors(name, src)
	for i, line := range strings.Split(strings.TrimSuffix(string(src), "\n"), "\n") {
		line = strings.TrimSuffix(line, "\r")
		parts := at(colored, i+1)
		if parts == nil || joined(parts) != line {
			parts = []DiffPart{{"", line}}
		}
		view.Lines = append(view.Lines, parts)
	}
	return view, nil
}
