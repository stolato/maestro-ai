package app

import (
	"context"
	"errors"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/stolato/maestro-ai/internal/lang"
)

// Branch is where the project is, and what the user can send to the remote or receive from it. It is compared with the branch of the same name
// there, as it was the last time git talked to the remote: Fetch does it.
type Branch struct {
	Name     string   `json:"name"`     // empty when the project is at a commit outside any branch
	Remote   string   `json:"remote"`   // usually origin, empty if there is none
	Head     string   `json:"head"`     // the last commit, empty without a repository or before the first one
	Ahead    int      `json:"ahead"`    // commits only here
	Behind   int      `json:"behind"`   // commits only there
	Commits  []string `json:"commits"`  // the subjects of the first ones that are only here
	There    string   `json:"there"`    // the last commit of the remote, empty if the branch is new
	Incoming []string `json:"incoming"` // the subjects of the first ones that are only there
	New      bool     `json:"new"`      // not in the remote yet
	Request  string   `json:"request"`  // the page that opens a pull request, empty if there is none to open
}

const maxCommits = 20

func (a *App) Branch() Branch { return branchOf(a.Project()) }

func branchOf(dir string) Branch {
	ask := func(args ...string) string {
		out, _ := gitIn(dir, args...)
		return strings.TrimSpace(string(out))
	}
	name, head := ask("symbolic-ref", "--short", "-q", "HEAD"), ask("rev-parse", "--verify", "-q", "HEAD")
	if name == "" || head == "" {
		return Branch{Head: head}
	}
	remote := ask("config", "branch."+name+".remote")
	if remotes := strings.Fields(ask("remote")); remote == "" || remote == "." {
		remote = ""
		for _, r := range remotes {
			if r == "origin" || len(remotes) == 1 {
				remote = r
			}
		}
	}
	if remote == "" {
		return Branch{Name: name, Head: head}
	}
	// Not the upstream: a branch started from origin/main follows main, and must not be sent there.
	there := "refs/remotes/" + remote + "/" + name
	b := Branch{Name: name, Remote: remote, Head: head, Commits: []string{}, Incoming: []string{}, There: ask("rev-parse", "--verify", "-q", there)}
	b.New = b.There == ""
	subjects := func(only ...string) []string {
		return strings.Split(ask(append([]string{"log", "--format=%s", "-" + strconv.Itoa(maxCommits)}, only...)...), "\n")
	}
	only := []string{head, "^" + b.There}
	if b.New {
		only = []string{head, "--not", "--remotes=" + remote}
	} else {
		b.Behind, _ = strconv.Atoi(ask("rev-list", "--count", b.There, "^"+head))
		if b.Behind > 0 {
			b.Incoming = subjects(b.There, "^"+head)
		}
	}
	b.Ahead, _ = strconv.Atoi(ask(append([]string{"rev-list", "--count"}, only...)...))
	if b.Ahead > 0 {
		b.Commits = subjects(only...)
	}
	main := strings.TrimPrefix(ask("symbolic-ref", "--short", "-q", "refs/remotes/"+remote+"/HEAD"), remote+"/")
	if !b.New && name != main && (main != "" || (name != "main" && name != "master")) {
		b.Request = requestPage(ask("remote", "get-url", remote), name)
	}
	return b
}

var scpAddress = regexp.MustCompile(`^(?:[^@/]+@)?([^:/]+):([^/].*)$`)

// requestPage is where the site of the remote opens a pull request. Nothing of the address but the site and the
// repository goes there: it may have a password.
func requestPage(remote, branch string) string {
	page, host := repoPage(remote)
	switch {
	case page == "":
		return ""
	case host == "github.com":
		return page + "/compare/" + strings.ReplaceAll(url.PathEscape(branch), "%2F", "/") + "?expand=1"
	case strings.HasPrefix(host, "gitlab."):
		return page + "/-/merge_requests/new?" + url.Values{"merge_request[source_branch]": {branch}}.Encode()
	case host == "bitbucket.org":
		return page + "/pull-requests/new?" + url.Values{"source": {branch}}.Encode()
	}
	return ""
}

func commitPage(remote, hash string) string {
	page, host := repoPage(remote)
	switch {
	case page == "":
		return ""
	case host == "github.com":
		return page + "/commit/" + hash
	case strings.HasPrefix(host, "gitlab."):
		return page + "/-/commit/" + hash
	case host == "bitbucket.org":
		return page + "/commits/" + hash
	}
	return ""
}

func repoPage(remote string) (page, host string) {
	repo := ""
	if m := scpAddress.FindStringSubmatch(remote); m != nil && !strings.Contains(remote, "://") {
		host, repo = m[1], m[2]
	} else if u, err := url.Parse(remote); err == nil && (u.Scheme == "https" || u.Scheme == "ssh") {
		host, repo = u.Hostname(), strings.Trim(u.Path, "/")
	}
	repo = strings.TrimSuffix(strings.TrimSuffix(repo, "/"), ".git")
	if !strings.Contains(repo, "/") {
		return "", ""
	}
	return "https://" + host + (&url.URL{Path: "/" + repo}).EscapedPath(), host
}

const pushTime = 5 * time.Minute // the hooks of the project may run its tests

// Push sends the branch as it was shown, to the one with the same name. It never forces.
func (a *App) Push(dir string, shown Branch) error {
	now := branchOf(dir)
	if dir != a.Project() || now.Name == "" || now.Remote == "" || now.Name != shown.Name || now.Remote != shown.Remote || now.Head != shown.Head {
		return lang.Error("o projeto mudou agora há pouco. Confira de novo antes de enviar")
	}
	ctx, cancel := context.WithTimeout(context.Background(), pushTime)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "-C", dir, "push", now.Remote, now.Head+":refs/heads/"+now.Name)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "LC_ALL=C")
	cmd.WaitDelay = time.Second
	out, err := cmd.CombinedOutput()
	text := strings.TrimSpace(string(out))
	switch {
	case ctx.Err() != nil:
		return lang.Error("o envio demorou demais e foi interrompido")
	case err != nil && (strings.Contains(text, "(fetch first)") || strings.Contains(text, "(non-fast-forward)")):
		return errors.New(now.Remote + "/" + now.Name + lang.T(" tem commits que não estão aqui. Verifique de novo para recebê-los antes"))
	case err != nil && text != "":
		return errors.New(text)
	case err != nil:
		return err
	}
	if out, _ := gitIn(dir, "config", "branch."+now.Name+".merge"); len(out) == 0 {
		gitWrite(dir, "", "branch", "-q", "--set-upstream-to="+now.Remote+"/"+now.Name, now.Name)
	}
	return nil
}
