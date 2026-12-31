package app

import (
	"bufio"
	"context"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/stolato/maestro-ai/internal/lang"
)

// Blame tells which commit wrote each line of a file, as it is in one commit.
type Blame struct {
	Commits []Commit `json:"commits"`
	Lines   []int    `json:"lines"` // for each line, which of Commits
}

const blameTime = 20 * time.Second // a long history takes a while

// Blame leaves out the commits that only changed spaces. head is the commit the page has the text of.
func (a *App) Blame(dir, head, name string) (Blame, error) {
	out := Blame{Commits: []Commit{}, Lines: []int{}}
	if err := a.checkCommit(dir, head); err != nil {
		return out, err
	}
	if secret(name) || !filepath.IsLocal(name) {
		return out, errSecret
	}
	ctx, cancel := context.WithTimeout(context.Background(), blameTime)
	defer cancel()
	cmd := gitCommand(ctx, dir, "blame", "--porcelain", "-w", "--no-textconv", head, "--", name)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return out, err
	}
	if err := cmd.Start(); err != nil {
		return out, err
	}
	seen, at := map[string]int{}, -1
	r := bufio.NewReader(pipe)
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			break
		}
		// Each line: "hash number number", what is known of the commit if it is its first time, and a tab before the text.
		key, value, _ := strings.Cut(strings.TrimSuffix(line, "\n"), " ")
		switch {
		case strings.HasPrefix(line, "\t"):
			out.Lines = append(out.Lines, at)
		case fullHash.MatchString(key):
			n, ok := seen[key]
			if !ok {
				n = len(out.Commits)
				seen[key] = n
				out.Commits = append(out.Commits, Commit{Hash: key})
			}
			at = n
		case at < 0:
		case key == "author":
			out.Commits[at].Author = value
		case key == "author-time":
			seconds, _ := strconv.ParseInt(value, 10, 64)
			out.Commits[at].At = seconds * 1000
		case key == "summary":
			out.Commits[at].Subject = value
		}
	}
	if err := cmd.Wait(); err != nil {
		if ctx.Err() != nil {
			return Blame{}, lang.Error("o histórico deste arquivo é longo demais para mostrar quem mudou cada linha")
		}
		return Blame{}, lang.Error("não consegui ver quem mudou cada linha deste arquivo")
	}
	return out, nil
}
