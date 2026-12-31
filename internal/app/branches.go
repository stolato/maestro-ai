package app

import (
	"errors"
	"fmt"
	"strings"

	"github.com/stolato/maestro-ai/internal/lang"
)

// BranchName is a branch the project can go to.
type BranchName struct {
	Name   string `json:"name"`
	Remote string `json:"remote"` // where it is, if it is not here yet
}

const maxBranches = 300

// Branches lists the ones here and then the ones only in the remote, the latest first.
func (a *App) Branches() []BranchName { return branchesOf(a.Project(), branchOf(a.Project()).Remote) }

func branchesOf(dir, remote string) []BranchName {
	out, here := []BranchName{}, map[string]bool{}
	list := func(prefix, remote string) {
		refs, _ := gitIn(dir, "for-each-ref", "--sort=-committerdate", fmt.Sprintf("--count=%d", maxBranches), "--format=%(refname)", prefix)
		for _, ref := range strings.Fields(string(refs)) {
			name := strings.TrimPrefix(ref, prefix)
			if here[name] || (remote != "" && name == "HEAD") {
				continue
			}
			here[name] = true
			out = append(out, BranchName{name, remote})
		}
	}
	list("refs/heads/", "")
	if remote != "" {
		list("refs/remotes/"+remote+"/", remote)
	}
	return out
}

// SwitchBranch takes the project to another branch, or to a new one started here. What is not committed goes along, as
// git does; it refuses if that would overwrite something.
func (a *App) SwitchBranch(dir, name string, create bool) error {
	return a.switchTo(dir, name, create, "HEAD")
}

// BranchAt starts a branch at a commit and takes the project there.
func (a *App) BranchAt(dir, name, hash string) error {
	if err := a.checkCommit(dir, hash); err != nil {
		return err
	}
	return a.switchTo(dir, name, true, hash)
}

func (a *App) switchTo(dir, name string, create bool, from string) error {
	if dir != a.Project() {
		return lang.Error("o projeto aberto mudou")
	}
	if _, err := gitIn(dir, "check-ref-format", "refs/heads/"+name); err != nil || strings.HasPrefix(name, "-") || name == "HEAD" {
		return fmt.Errorf(lang.T("o git não aceita %q como nome de branch"), name)
	}
	if a.busyIn(dir) {
		return lang.Error("há alguém trabalhando neste projeto. Espere terminar para não mudar a branch no meio")
	}
	var known *BranchName
	for _, b := range branchesOf(dir, branchOf(dir).Remote) {
		if b.Name == name {
			known = &b
		}
	}
	args := []string{"switch", "-q", "--no-overwrite-ignore", "--no-guess", name}
	switch {
	case create && known != nil:
		return fmt.Errorf(lang.T("a branch %s já existe"), name)
	case create:
		args = []string{"switch", "-q", "--no-overwrite-ignore", "--no-track", "-c", name, from}
	case known == nil:
		return fmt.Errorf(lang.T("a branch %s não existe mais"), name)
	case known.Remote != "":
		args = []string{"switch", "-q", "--no-overwrite-ignore", "-c", name, "--track", known.Remote + "/" + name}
	}
	err := gitWrite(dir, "", args...)
	if err != nil && strings.Contains(err.Error(), "would be overwritten") {
		return errors.New(lang.T("a outra branch tem versões diferentes de arquivos que você ainda não commitou. Faça o commit ou descarte antes. Nada foi alterado.\n\n") + err.Error())
	}
	if err != nil && (strings.Contains(err.Error(), "already used by worktree") || strings.Contains(err.Error(), "already checked out")) {
		return fmt.Errorf(lang.T("a branch %s está aberta em outra tarefa ou pasta deste projeto, e o git só a deixa em uma de cada vez"), name)
	}
	return err
}
