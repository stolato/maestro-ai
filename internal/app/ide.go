package app

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"

	"github.com/stolato/maestro-ai/internal/lang"
)

// ide is a code editor installed in this computer. args opens a file in a line, with the project around it if it can.
type ide struct {
	name string
	args func(dir, file, line string) []string
}

func likeCode(bin string) func(dir, file, line string) []string {
	return func(dir, file, line string) []string { return []string{bin, dir, "-g", file + ":" + line} }
}
func likeZed(bin string) func(dir, file, line string) []string {
	return func(dir, file, line string) []string { return []string{bin, dir, file + ":" + line} }
}

// IDEs lists the code editors found, by name.
func (a *App) IDEs() []string {
	out := []string{}
	for _, i := range ides() {
		out = append(out, i.name)
	}
	return out
}

// OpenInIDE opens a file of the project in another editor.
func (a *App) OpenInIDE(dir, name string, line int, with string) error {
	root, _, err := openListed(dir, name)
	if err != nil {
		return err
	}
	root.Close()
	for _, i := range ides() {
		if i.name != with {
			continue
		}
		args := i.args(dir, filepath.Join(dir, name), strconv.Itoa(max(1, line)))
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir, _ = os.UserHomeDir()
		if err := cmd.Start(); err != nil {
			return err
		}
		go cmd.Wait()
		return nil
	}
	return errors.New(with + lang.T(" não foi encontrado"))
}
