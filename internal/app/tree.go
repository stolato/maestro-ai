package app

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/stolato/maestro-ai/internal/lang"
)

// Folders lists the project's empty folders, each with a / at the end: git, and so Files, only knows about files. It is
// null when the project is not in a git repository, where the list of files does not work.
func (a *App) Folders() []string {
	project := a.Project()
	out := []string{}
	fresh, err := gitIn(project, "ls-files", "-o", "--exclude-standard", "--directory", "-z")
	if err != nil {
		return nil
	}
	list, _ := gitIn(project, "ls-files", "-oi", "--exclude-standard", "--directory", "-z")
	ignored := strings.Split(string(list), "\x00")
	for _, top := range strings.Split(string(fresh), "\x00") {
		if !strings.HasSuffix(top, "/") {
			continue
		}
		filepath.WalkDir(filepath.Join(project, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil || !d.IsDir() {
				return nil
			}
			rel, _ := filepath.Rel(project, p)
			if d.Name() == ".git" || slices.Contains(ignored, rel+"/") {
				return fs.SkipDir
			}
			if inside, err := os.ReadDir(p); err == nil && len(inside) == 0 {
				out = append(out, rel+"/")
			}
			return nil
		})
	}
	return out
}

// inTree refuses the paths that must not be created, moved or removed in the app.
func inTree(name string) error {
	for _, part := range strings.Split(name, "/") {
		if strings.EqualFold(part, ".git") {
			return lang.Error("a pasta .git é do próprio git e não pode ser mudada aqui")
		}
	}
	if name == "." || !filepath.IsLocal(name) || path.Clean(name) != name || strings.ContainsAny(name, "\x00\r\n") {
		return lang.Error("caminho inválido: use um dentro do projeto, como src/app.ts")
	}
	if secret(name) && !envFile(name) {
		return lang.Error("arquivos de senhas e chaves não são mostrados nem mudados aqui")
	}
	return nil
}

// free tells if something new can be put in a path, and makes the folders that lead to it.
func free(root *os.Root, project, name string, folder bool) error {
	if err := inTree(name); err != nil {
		return err
	}
	if _, err := root.Lstat(name); err == nil {
		return errors.New(lang.T("já existe: ") + name)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	asked := name
	if folder {
		asked += "/"
	}
	// Not gitIn: this command refuses its GIT_LITERAL_PATHSPECS.
	if exec.Command("git", "-C", project, "check-ignore", "-q", "--", "./"+asked).Run() == nil && !envFile(name) {
		return lang.Error("o .gitignore do projeto ignora este caminho, então ele não apareceria na lista")
	}
	return root.MkdirAll(path.Dir(name), 0o755)
}

func (a *App) openTree(dir string) (*os.Root, error) {
	if dir != a.Project() {
		return nil, lang.Error("o projeto aberto mudou")
	}
	return os.OpenRoot(dir)
}

// Create makes an empty file, or a folder, and the folders that lead to it.
func (a *App) Create(dir, name string, folder bool) error {
	root, err := a.openTree(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := free(root, dir, name, folder); err != nil {
		return err
	}
	if folder {
		return root.Mkdir(name, 0o755)
	}
	mode := fs.FileMode(0o644)
	if envFile(name) {
		mode = 0o600
	}
	f, err := root.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	return f.Close()
}

// Rename moves a file or folder to another path of the project, never over something else.
func (a *App) Rename(dir, from, to string) error {
	root, err := a.openTree(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := inTree(from); err != nil {
		return err
	}
	st, err := root.Lstat(from)
	if err != nil {
		return err
	}
	if strings.HasPrefix(to, from+"/") {
		return lang.Error("uma pasta não pode ir para dentro dela mesma")
	}
	// On a Mac, a.ts and A.ts are the same file: changing only the case is not writing over something.
	if there, err := root.Lstat(to); err == nil && os.SameFile(st, there) && strings.EqualFold(from, to) && from != to {
		if err := inTree(to); err != nil {
			return err
		}
	} else if err := free(root, dir, to, st.IsDir()); err != nil {
		return err
	}
	return root.Rename(from, to)
}

// Remove takes a file or folder out of the project. It goes to the folder of what was discarded, with all it had.
func (a *App) Remove(dir, name string) error {
	root, err := a.openTree(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	if err := inTree(name); err != nil {
		return err
	}
	st, err := root.Lstat(name) // also refuses a path that leaves the project through a link
	if err != nil {
		return err
	}
	from, backup := filepath.Join(dir, name), filepath.Join(discardedDir(), time.Now().Format("20060102-150405.000"), name)
	if err := os.MkdirAll(filepath.Dir(backup), 0o700); err != nil {
		return err
	}
	if err = os.Rename(from, backup); !errors.Is(err, syscall.EXDEV) {
		return err
	}
	// The project is in another disk.
	switch {
	case st.IsDir():
		err = os.CopyFS(backup, os.DirFS(from))
	case st.Mode().IsRegular():
		var b []byte
		if b, err = os.ReadFile(from); err == nil {
			err = os.WriteFile(backup, b, 0o600)
		}
	default:
		var target string
		if target, err = os.Readlink(from); err == nil {
			err = os.Symlink(target, backup)
		}
	}
	if err != nil {
		return err
	}
	return root.RemoveAll(name)
}
