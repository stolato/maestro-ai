package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/stolato/maestro-ai/internal/lang"
)

type Change struct {
	Path    string `json:"path"`
	Status  string `json:"status"` // new | changed | deleted
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
	Updated int64  `json:"updated"`
}

const maxDiff = 300_000

// git only reads: no optional locks, so it never gets in the way of an agent's own git command.
func (a *App) git(args ...string) ([]byte, error) { return gitIn(a.Project(), args...) }

func gitIn(dir string, args ...string) ([]byte, error) {
	return gitCommand(context.Background(), dir, args...).Output()
}

func gitCommand(ctx context.Context, dir string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir, "-c", "log.showSignature=false"}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_LITERAL_PATHSPECS=1")
	return cmd
}

// Changes lists what is not committed yet, including new files. The paths start at the project, which may be a folder of
// a larger repository.
func (a *App) Changes() []Change { return changesIn(a.Project()) }

func changesIn(dir string) []Change {
	out := []Change{}
	diff, _ := gitIn(dir, "diff", "HEAD", "--relative", "--numstat", "-z", "--no-renames", "--no-ext-diff")
	for _, line := range strings.Split(string(diff), "\x00") {
		f := strings.SplitN(line, "\t", 3)
		if len(f) != 3 {
			continue
		}
		c := Change{Path: f[2], Status: "changed"}
		c.Added, _ = strconv.Atoi(f[0]) // "-" for binary files
		c.Removed, _ = strconv.Atoi(f[1])
		out = append(out, c)
	}
	untracked, _ := gitIn(dir, "ls-files", "-o", "--exclude-standard", "-z")
	for _, p := range strings.Split(string(untracked), "\x00") {
		if p != "" {
			out = append(out, Change{Path: p, Status: "new"})
		}
	}
	for i := range out {
		if st, err := os.Lstat(filepath.Join(dir, out[i].Path)); err == nil {
			out[i].Updated = st.ModTime().UnixMilli()
		} else {
			out[i].Status = "deleted"
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out
}

// FileDiff returns the diff of one file listed by Changes.
func (a *App) FileDiff(path string) (string, error) {
	out, err := a.git("diff", "HEAD", "--no-renames", "--no-ext-diff", "--no-color", "--", path)
	if err != nil {
		return "", err
	}
	if len(out) == 0 {
		if listed, _ := a.git("ls-files", "-o", "--exclude-standard", "--", path); len(listed) == 0 {
			return "", nil // committed meanwhile, or not a project file
		}
		// Exit status 1 only means "there are differences".
		var exit *exec.ExitError
		if out, err = a.git("diff", "--no-index", "--no-ext-diff", "--no-color", "--", "/dev/null", path); err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 1) {
			return "", err
		}
	}
	if len(out) > maxDiff {
		out = append(bytes.ToValidUTF8(out[:maxDiff], nil), lang.T("\n… diff cortado: arquivo muito grande")...)
	}
	return string(out), nil
}
