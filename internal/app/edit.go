package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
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
	root, _, err := openListed(dir, name)
	if err != nil {
		return "", err
	}
	defer root.Close()
	return editable(root, name)
}

func editable(root *os.Root, name string) (string, error) {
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
		// The text box of the page only knows \n: which line had which ending would be lost.
		return "", errors.New("este arquivo mistura tipos de quebra de linha e não pode ser editado aqui")
	}
	return string(src), nil
}

// Colors gives the colors of a text being edited.
func (a *App) Colors(name, text string) [][]DiffPart { return coloredLines(name, text) }

// SaveFile replaces the text of a file. before is what EditFile returned: if an agent changed the file since, nothing is written.
func (a *App) SaveFile(dir, name, before, text string) error {
	if dir != a.Project() {
		return errors.New("o projeto aberto mudou")
	}
	root, st, err := openListed(dir, name)
	if err != nil {
		return err
	}
	defer root.Close()
	if st.Mode().Perm()&0o200 == 0 {
		return errors.New("este arquivo é só para leitura")
	}
	now, err := editable(root, name)
	if err != nil {
		return err
	}
	if now != before {
		return errors.New("o arquivo mudou no disco depois que você abriu, e nada foi salvo. Copie o que você mudou, cancele e abra de novo")
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if strings.Contains(before, "\r\n") {
		text = strings.ReplaceAll(text, "\n", "\r\n")
	}
	// Written beside it and then renamed, so a failure never leaves half a file.
	fresh := fmt.Sprintf("%s.%d.tmp", name, time.Now().UnixNano())
	f, err := root.OpenFile(fresh, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = f.WriteString(text)
	err = errors.Join(err, f.Chmod(st.Mode().Perm()), f.Sync(), f.Close())
	if err == nil {
		err = root.Rename(fresh, name)
	}
	if err != nil {
		root.Remove(fresh)
	}
	return err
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
		Type: runtime.QuestionDialog, Title: "Sair sem salvar?", Message: "O arquivo que você está editando tem mudanças não salvas.",
		Buttons: []string{"Sair", "Continuar editando"}, DefaultButton: "Continuar editando", CancelButton: "Continuar editando",
	})
	return err == nil && answer != "Sair" && answer != "Yes" // Linux has its own buttons
}
