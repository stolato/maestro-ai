package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// EditFile returns the whole text of a file, to be changed and given back to SaveFile.
func (a *App) EditFile(dir, name string) (string, error) {
	if dir != a.Project() {
		return "", errors.New("o projeto aberto mudou")
	}
	root, st, err := openListed(dir, name)
	if err != nil {
		return "", err
	}
	defer root.Close()
	return editable(root, st, name)
}

func editable(root *os.Root, st os.FileInfo, name string) (string, error) {
	if st.Mode().Perm()&0o200 == 0 {
		return "", errors.New("este arquivo é só para leitura")
	}
	f, err := root.Open(name)
	if err != nil {
		return "", err
	}
	defer f.Close()
	src, err := io.ReadAll(io.LimitReader(f, maxColored+1))
	if err != nil {
		return "", err
	}
	switch crlf := bytes.Count(src, []byte("\r\n")); {
	case len(src) > maxColored:
		return "", errors.New("arquivo grande demais para editar aqui")
	case bytes.IndexByte(src, 0) >= 0 || !utf8.Valid(src):
		return "", errors.New("só arquivos de texto em UTF-8 podem ser editados aqui")
	case bytes.Count(src, []byte("\r")) != crlf || (crlf > 0 && crlf != bytes.Count(src, []byte("\n"))):
		// The editor only gives back \n: which line had which ending would be lost.
		return "", errors.New("este arquivo mistura tipos de quebra de linha e não pode ser editado aqui")
	}
	return string(src), nil
}

// Committed returns a file as it is in the last commit, to mark what changed since. Null when it is not there.
func (a *App) Committed(dir, name string) *string {
	if dir != a.Project() || secret(name) || !filepath.IsLocal(name) {
		return nil
	}
	b, err := gitIn(dir, "show", "HEAD:./"+name)
	if err != nil || len(b) > maxColored || bytes.IndexByte(b, 0) >= 0 || !utf8.Valid(b) {
		return nil
	}
	text := string(b)
	return &text
}

// SaveFile replaces the text of a file and returns what is now in it. before is what EditFile returned: if an agent changed the file since, nothing is written.
func (a *App) SaveFile(dir, name, before, text string) (string, error) {
	if dir != a.Project() {
		return "", errors.New("o projeto aberto mudou")
	}
	root, st, err := openListed(dir, name)
	if err != nil {
		return "", err
	}
	defer root.Close()
	now, err := editable(root, st, name)
	if err != nil {
		return "", err
	}
	if now != before {
		return "", errors.New("o arquivo mudou no disco depois que você começou a editar, e nada foi salvo. Copie o que você mudou, descarte e refaça")
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if strings.Contains(before, "\r\n") {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	// Written beside it and then renamed, so a failure never leaves half a file.
	fresh := fmt.Sprintf("%s.%d.tmp", name, time.Now().UnixNano())
	f, err := root.OpenFile(fresh, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(text)
	err = errors.Join(err, f.Chmod(st.Mode().Perm()), f.Sync(), f.Close())
	if err == nil {
		err = root.Rename(fresh, name)
	}
	if err != nil {
		root.Remove(fresh)
	}
	return text, err
}

// SetEditing is called by the page when there is something typed and not saved, and when there no longer is.
func (a *App) SetEditing(on bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.editing = on
}

// keepEditing asks before quitting with something not saved. True keeps the app open.
func (a *App) keepEditing(ctx context.Context) bool {
	a.mu.Lock()
	editing := a.editing
	a.mu.Unlock()
	if !editing {
		return false
	}
	answer, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
		Type: runtime.QuestionDialog, Title: "Sair sem salvar?", Message: "Há arquivos com mudanças não salvas.",
		Buttons: []string{"Sair", "Continuar editando"}, DefaultButton: "Continuar editando", CancelButton: "Continuar editando",
	})
	return err == nil && answer != "Sair" && answer != "Yes" // Linux has its own buttons
}
