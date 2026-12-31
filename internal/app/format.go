package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/stolato/maestro-ai/internal/lang"
)

// formatter finds what formats a file: gofmt, or the Prettier installed in the project, which runs code of the project.
func formatter(dir, name string) (label string, args []string) {
	switch strings.ToLower(path.Ext(name)) {
	case ".go":
		if p, err := exec.LookPath("gofmt"); err == nil {
			return "gofmt", []string{p}
		}
	case ".js", ".jsx", ".mjs", ".cjs", ".ts", ".tsx", ".mts", ".cts", ".json", ".jsonc", ".json5", ".css", ".scss", ".less", ".html", ".vue", ".md", ".mdx", ".yaml", ".yml", ".graphql":
		if !filepath.IsLocal(name) {
			return "", nil
		}
		// From the folder of the file up to the project, as a repository may have many packages.
		for at := path.Dir(name); ; at = path.Dir(at) {
			bin := filepath.Join(dir, at, "node_modules", ".bin", "prettier")
			if st, err := os.Stat(bin); err == nil && !st.IsDir() {
				return "Prettier", []string{bin, "--stdin-filepath", filepath.Join(dir, name)}
			}
			if at == "." {
				break
			}
		}
	}
	return "", nil
}

// Formatter tells the name of what formats a file, empty when there is nothing.
func (a *App) Formatter(dir, name string) string {
	label, _ := formatter(dir, name)
	return label
}

// Format returns the text formatted. The file is not touched.
func (a *App) Format(dir, name, text string) (string, error) {
	if dir != a.Project() {
		return "", lang.Error("o projeto aberto mudou")
	}
	label, args := formatter(dir, name)
	if label == "" {
		return text, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir, cmd.Stdin, cmd.WaitDelay = dir, strings.NewReader(text), time.Second
	var out, fault bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &fault
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return "", errors.New(label + lang.T(" demorou demais"))
		}
		first, _, _ := strings.Cut(strings.TrimSpace(fault.String()), "\n")
		if first == "" {
			first = err.Error()
		}
		return "", errors.New(label + ": " + first)
	}
	if out.Len() == 0 && strings.TrimSpace(text) != "" {
		return "", errors.New(label + lang.T(" não devolveu nada"))
	}
	return out.String(), nil
}
