package app

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/stolato/maestro-ai/internal/lang"
)

// Fetch asks the remote what is new there. It changes neither the files nor the branch, so agents may be at work.
func (a *App) Fetch(dir string) error {
	b := branchOf(dir)
	if dir != a.Project() || b.Remote == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "fetch", "-q", "--no-write-fetch-head", b.Remote)
	// It also runs by itself: it must never open a window asking for a password.
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=false", "SSH_ASKPASS_REQUIRE=never", "LC_ALL=C")
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil {
		return errors.New(b.Remote + lang.T(" demorou demais para responder"))
	}
	if text := strings.TrimSpace(string(out)); err != nil && text != "" {
		return errors.New(text)
	}
	return err
}

// Pull brings the commits that were shown. It only moves the branch forward: it never merges, and git refuses if a
// file that is not committed would be overwritten.
func (a *App) Pull(dir string, shown Branch) error {
	now := branchOf(dir)
	if dir != a.Project() || now.Name == "" || now.Name != shown.Name || now.Remote != shown.Remote || now.Head != shown.Head || now.There != shown.There {
		return lang.Error("o projeto mudou agora há pouco. Confira de novo antes de receber")
	}
	if now.Behind == 0 {
		return nil
	}
	if now.Ahead > 0 {
		return lang.Error("há commits novos dos dois lados: é preciso juntá-los antes")
	}
	if a.busyIn(dir) {
		return lang.Error("há alguém trabalhando neste projeto. Espere terminar para não trocar os arquivos no meio")
	}
	err := gitWrite(dir, "", "-c", "merge.autoStash=false", "merge", "-q", "--ff-only", "--no-overwrite-ignore", now.There)
	if err != nil && strings.Contains(err.Error(), "would be overwritten") {
		return errors.New(lang.T("os commits novos mudam arquivos que você ainda não commitou. Faça o commit ou descarte antes. Nada foi alterado.\n\n") + err.Error())
	}
	return err
}

// busyIn tells if a PM, an agent or a conversation open elsewhere is at work in the repository of dir.
func (a *App) busyIn(dir string) bool {
	root := func(dir string) string {
		out, _ := gitIn(dir, "rev-parse", "--show-toplevel")
		return strings.TrimSpace(string(out))
	}
	here, at := root(dir), []string{}
	a.mu.Lock()
	for _, p := range a.procs {
		if p.busy || a.working(p) {
			at = append(at, p.project)
		}
	}
	for _, o := range a.outside {
		if o.Status == "busy" && o.Cwd != "" {
			at = append(at, o.Cwd)
		}
	}
	a.mu.Unlock()
	for _, d := range at {
		if root(d) == here {
			return true
		}
	}
	return false
}
