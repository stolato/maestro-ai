package app

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type Ref struct {
	Name string `json:"name"`
	Kind string `json:"kind"` // head | branch | remote | tag. head is the branch of now, or HEAD without one
}

type Commit struct {
	Hash    string   `json:"hash"`
	Parents []string `json:"parents"`
	Author  string   `json:"author"`
	At      int64    `json:"at"`
	Subject string   `json:"subject"`
	Refs    []Ref    `json:"refs"`
	Unsent  bool     `json:"unsent"` // in no remote, when there is one
}

type HistoryQuery struct {
	All   bool   `json:"all"`   // every branch, not only the one of now
	Text  string `json:"text"`  // in the subject or the author, or the start of the hash
	Path  string `json:"path"`  // only what changed this file
	Limit int    `json:"limit"` // how many from the latest
}

type History struct {
	Commits []Commit `json:"commits"`
	More    bool     `json:"more"`
}

const commitFormat = "--format=%H%x1f%P%x1f%an%x1f%at%x1f%D%x1f%s"

// History lists the commits, children before their parents.
func (a *App) History(dir string, q HistoryQuery) (History, error) {
	out := History{Commits: []Commit{}}
	if dir != a.Project() {
		return out, errors.New("o projeto mudou")
	}
	if _, err := gitIn(dir, "rev-parse", "--verify", "-q", "HEAD"); err != nil {
		return out, nil // no commits yet
	}
	args := []string{"log", "-z", "--topo-order", "--decorate=full", "--no-show-signature", commitFormat}
	if q.All {
		args = append(args, "--branches", "--remotes", "--tags")
	}
	if q.Path != "" && filepath.IsLocal(q.Path) {
		args = append(args, "--follow", "HEAD", "--", q.Path)
	} else {
		args = append(args, "HEAD", "--")
	}
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	cmd := gitCommand(ctx, dir, args...)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return out, err
	}
	if err := cmd.Start(); err != nil {
		return out, err
	}
	// Read as it comes, and stopped when there is enough: a long history is not all read.
	unsent, text, r := unsentIn(dir), strings.ToLower(strings.TrimSpace(q.Text)), bufio.NewReader(pipe)
	for {
		line, readErr := r.ReadString(0)
		if c, ok := parseCommit(strings.TrimSuffix(line, "\x00")); ok && (text == "" || strings.HasPrefix(c.Hash, text) ||
			strings.Contains(strings.ToLower(c.Subject), text) || strings.Contains(strings.ToLower(c.Author), text)) {
			if len(out.Commits) == max(q.Limit, 1) {
				out.More = true
				break
			}
			c.Unsent = unsent[c.Hash]
			out.Commits = append(out.Commits, c)
		}
		if readErr != nil {
			break
		}
	}
	late := ctx.Err() != nil
	if out.More {
		stop()
	}
	err = cmd.Wait()
	if late {
		return out, errors.New("o histórico demorou demais para responder")
	}
	if err != nil && !out.More && len(out.Commits) == 0 {
		return out, gitFault(err)
	}
	return out, nil
}

func gitFault(err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && len(exit.Stderr) > 0 {
		return errors.New(strings.TrimSpace(string(exit.Stderr)))
	}
	return err
}

func parseCommit(line string) (Commit, bool) {
	f := strings.SplitN(strings.ToValidUTF8(line, "�"), "\x1f", 6)
	if len(f) != 6 {
		return Commit{}, false
	}
	at, _ := strconv.ParseInt(f[3], 10, 64)
	c := Commit{Hash: f[0], Parents: strings.Fields(f[1]), Author: f[2], At: at * 1000, Subject: f[5], Refs: []Ref{}}
	for _, ref := range strings.Split(f[4], ", ") {
		ref, head := strings.CutPrefix(ref, "HEAD -> ")
		ref = strings.TrimPrefix(ref, "tag: ")
		kind := ""
		for prefix, k := range map[string]string{"refs/heads/": "branch", "refs/remotes/": "remote", "refs/tags/": "tag"} {
			if name, ok := strings.CutPrefix(ref, prefix); ok {
				ref, kind = name, k
				break
			}
		}
		if head || ref == "HEAD" {
			kind = "head"
		}
		if kind != "" && !(kind == "remote" && strings.HasSuffix(ref, "/HEAD")) {
			c.Refs = append(c.Refs, Ref{ref, kind})
		}
	}
	return c, true
}

func unsentIn(dir string) map[string]bool {
	set := map[string]bool{}
	if remotes, _ := gitIn(dir, "for-each-ref", "--count=1", "refs/remotes"); len(remotes) == 0 {
		return set
	}
	list, _ := gitIn(dir, "rev-list", "-1000", "--branches", "HEAD", "--not", "--remotes")
	for _, hash := range strings.Fields(string(list)) {
		set[hash] = true
	}
	return set
}

type CommitView struct {
	Commit
	Message string   `json:"message"` // without the subject
	Files   []Change `json:"files"`   // against the first parent
	Here    bool     `json:"here"`    // part of the branch of now
	Page    string   `json:"page"`    // on the site of the remote, empty if it is not there
}

var fullHash = regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`)

func (a *App) checkCommit(dir, hash string) error {
	if dir != a.Project() || !fullHash.MatchString(hash) {
		return errors.New("commit não encontrado neste projeto")
	}
	return nil
}

// showArgs shows what a commit changed. A merge is compared with the branch it was made in.
func showArgs(hash string, args ...string) []string {
	return append([]string{"show", "--first-parent", "-m", "--format=", "--no-show-signature", "--no-renames", "--no-ext-diff", "--no-color", "--relative"}, append(args, hash, "--")...)
}

// ShowCommit tells what a commit is and the files it changed.
func (a *App) ShowCommit(dir, hash string) (CommitView, error) {
	v := CommitView{Files: []Change{}}
	if err := a.checkCommit(dir, hash); err != nil {
		return v, err
	}
	head, err := gitIn(dir, "show", "-s", "--no-show-signature", "--decorate=full", commitFormat+"%x1f%b", hash, "--")
	if err != nil {
		return v, gitFault(err)
	}
	// The subject has no line break, and what comes after the last mark is the body.
	line, body, _ := strings.Cut(string(head), "\n")
	if i := strings.LastIndex(line, "\x1f"); i >= 0 {
		body = line[i+1:] + "\n" + body
		line = line[:i]
	}
	v.Commit, _ = parseCommit(line)
	v.Unsent = unsentIn(dir)[hash]
	v.Here = isHere(dir, hash)
	if remote := branchOf(dir).Remote; remote != "" {
		if there, _ := gitIn(dir, "for-each-ref", "--count=1", "--contains="+hash, "refs/remotes/"+remote+"/"); len(there) > 0 {
			address, _ := gitIn(dir, "remote", "get-url", remote)
			v.Page = commitPage(strings.TrimSpace(string(address)), hash)
		}
	}
	v.Message = strings.TrimSpace(strings.ToValidUTF8(body, "�"))
	kinds := map[string]string{}
	names, err := gitIn(dir, showArgs(hash, "--name-status", "-z")...)
	if err != nil {
		return v, gitFault(err)
	}
	for f := strings.Split(string(names), "\x00"); len(f) >= 2; f = f[2:] {
		kinds[f[1]] = map[string]string{"A": "new", "D": "deleted"}[strings.TrimSpace(f[0])]
	}
	stats, err := gitIn(dir, showArgs(hash, "--numstat", "-z")...)
	if err != nil {
		return v, gitFault(err)
	}
	for _, s := range strings.Split(string(stats), "\x00") {
		f := strings.SplitN(strings.TrimLeft(s, "\n"), "\t", 3)
		if len(f) != 3 {
			continue
		}
		c := Change{Path: f[2], Status: kinds[f[2]]}
		if c.Status == "" {
			c.Status = "changed"
		}
		c.Added, _ = strconv.Atoi(f[0]) // "-" for binary files
		c.Removed, _ = strconv.Atoi(f[1])
		v.Files = append(v.Files, c)
	}
	return v, nil
}

// CommitDiff is what a commit changed in one file.
func (a *App) CommitDiff(dir, hash, name string) ([]DiffLine, error) {
	if err := a.checkCommit(dir, hash); err != nil {
		return nil, err
	}
	if !filepath.IsLocal(name) {
		return nil, errors.New("arquivo fora do projeto")
	}
	if secret(name) {
		return nil, errors.New("este arquivo pode ter senhas ou chaves e não é mostrado aqui")
	}
	diff, err := gitIn(dir, append(showArgs(hash, "--patch"), name)...)
	if err != nil {
		return nil, gitFault(err)
	}
	if len(diff) > maxDiff {
		diff = append(bytes.ToValidUTF8(diff[:maxDiff], nil), "\n… diff cortado: arquivo muito grande"...)
	}
	before, _ := gitIn(dir, "show", hash+"^:./"+name)
	after, _ := gitIn(dir, "show", hash+":./"+name)
	return diffLines(string(diff), colors(name, before), colors(name, after)), nil
}

func isHere(dir, hash string) bool {
	_, err := gitIn(dir, "merge-base", "--is-ancestor", hash, "HEAD")
	return err == nil
}

// Revert undoes a commit with a new one. The history stays, and so does what is not committed: if the files changed too
// much since, nothing is done.
func (a *App) Revert(dir, hash string) error {
	if err := a.checkCommit(dir, hash); err != nil {
		return err
	}
	if branchOf(dir).Name == "" {
		return errors.New("o projeto não está em uma branch. Vá para uma antes")
	}
	if !isHere(dir, hash) {
		return errors.New("este commit não faz parte da branch atual")
	}
	if a.busyIn(dir) {
		return errors.New("há alguém trabalhando neste projeto. Espere terminar para não trocar os arquivos no meio")
	}
	// Going back from a failure must never end what someone else started.
	for _, ref := range []string{"MERGE_HEAD", "REVERT_HEAD", "CHERRY_PICK_HEAD"} {
		if started(dir, ref) {
			return errors.New("há um merge, revert ou cherry-pick pela metade neste projeto. Termine-o antes")
		}
	}
	args := []string{"revert", "--no-edit"}
	if parents, _ := gitIn(dir, "rev-parse", hash+"^@"); len(strings.Fields(string(parents))) > 1 {
		args = append(args, "-m", "1")
	}
	err := gitWrite(dir, "", append(args, hash)...)
	if err == nil {
		return nil
	}
	if strings.Contains(err.Error(), "would be overwritten") {
		return errors.New("desfazer este commit muda arquivos que você ainda não commitou. Faça o commit ou descarte antes. Nada foi alterado")
	}
	if started(dir, "REVERT_HEAD") {
		if back := gitWrite(dir, "", "revert", "--abort"); back != nil {
			return errors.New("o revert parou no meio e não consegui voltar. Peça ajuda ao PM antes de continuar.\n\n" + back.Error())
		}
		return errors.New("não dá para desfazer sozinho: ou os mesmos trechos mudaram depois, ou ele já foi desfeito. Nada foi alterado. O PM pode resolver isso com você")
	}
	return err
}

func started(dir, ref string) bool {
	_, err := gitIn(dir, "rev-parse", "--verify", "-q", ref)
	return err == nil
}
