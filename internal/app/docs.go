package app

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/stolato/maestro-ai/internal/claude"
	"github.com/stolato/maestro-ai/internal/lang"
)

type Doc struct {
	Path    string `json:"path"`
	Updated int64  `json:"updated"`
}

// Docs lists the project's Markdown files, newest first, leaving out what git ignores and hidden folders.
// shortcut: needs a git repository, walk the folder instead if a project without git shows up.
func (a *App) Docs() []Doc {
	project := a.Project()
	out := []Doc{}
	list, err := exec.Command("git", "-C", project, "ls-files", "-co", "--exclude-standard", "-z", "--", ":(icase)*.md").Output()
	if err != nil {
		return out
	}
	for _, p := range strings.Split(string(list), "\x00") {
		if p == "" || strings.HasPrefix(p, ".") || strings.Contains(p, "/.") {
			continue
		}
		if st, err := os.Stat(filepath.Join(project, p)); err == nil {
			out = append(out, Doc{p, st.ModTime().UnixMilli()})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Updated > out[j].Updated })
	return out
}

// openIn opens a file inside dir. os.Root refuses paths and symlinks that lead outside it.
func openIn(dir, name string) (*os.File, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	// A link may stay inside and still give a file of passwords another name.
	if real, err := filepath.EvalSymlinks(filepath.Join(dir, name)); err == nil && (secret(real) || strings.Contains(real, "/.git/")) {
		return nil, errSecret
	}
	return root.Open(name)
}

// ReadDoc returns a Markdown file as safe HTML.
func (a *App) ReadDoc(name string) (string, error) {
	if !strings.EqualFold(path.Ext(name), ".md") {
		return "", lang.Error("só arquivos .md podem ser abertos")
	}
	f, err := openIn(a.Project(), name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	src, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	var buf bytes.Buffer
	err = claude.Markdown.Convert(src, &buf)
	return buf.String(), err
}

// ServeHTTP gives the page the images used in documents (/project/) and in messages (/attachment/).
func (a *App) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	dir := a.Project()
	name, ok := strings.CutPrefix(r.URL.Path, "/project/")
	if !ok {
		dir = attachmentsDir()
		name, ok = strings.CutPrefix(r.URL.Path, "/attachment/")
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".svg":
	default:
		ok = false
	}
	if !ok {
		http.NotFound(w, r)
		return
	}
	f, err := openIn(dir, name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		http.NotFound(w, r)
		return
	}
	http.ServeContent(w, r, name, st.ModTime(), f)
}
