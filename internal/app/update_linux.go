package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"strconv"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/stolato/maestro-ai/internal/lang"
)

const releasesPage = "https://github.com/stolato/maestro-ai/releases/latest"

// replace puts the release in the place of this program, and returns the command that opens it when this process ends.
func (a *App) replace(r release, exe string) (*exec.Cmd, error) {
	err := install(r, exe, dataDir())
	if errors.Is(err, fs.ErrPermission) {
		// Installed for the whole system, by a package manager or by root: it is updated the same way.
		runtime.BrowserOpenURL(a.ctx, releasesPage)
		return nil, fmt.Errorf(lang.T("sem permissão para alterar %s. Abri a página da versão nova no navegador"), filepath.Dir(exe))
	}
	if err != nil {
		return nil, err
	}
	return exec.Command("/bin/sh", "-c", `while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; exec "$2"`,
		"sh", strconv.Itoa(os.Getpid()), exe), nil
}

func dataDir() string {
	if dir := os.Getenv("XDG_DATA_HOME"); filepath.IsAbs(dir) {
		return dir
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".local", "share")
}

// install puts the program of the release in the place of exe, and updates the launcher entry and the icon if
// install.sh put them in data.
func install(r release, exe, data string) error {
	// Beside the program: a rename only works inside the same disk.
	tmp, err := os.MkdirTemp(filepath.Dir(exe), ".maestro-update-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	pack := filepath.Join(tmp, "new.tar.gz")
	if err := download(r, "-linux-"+goruntime.GOARCH+".tar.gz", pack); err != nil {
		return err
	}
	if err := unpack(pack, tmp); err != nil {
		return err
	}
	fresh := filepath.Join(tmp, "maestro")
	// It also fails here, and not after replacing the app, when a library it needs is missing.
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	version, err := exec.CommandContext(ctx, fresh, "--version").CombinedOutput()
	if err != nil {
		return fmt.Errorf(lang.T("a versão nova não abre neste sistema: %w: %s"), err, bytes.TrimSpace(version))
	}
	if string(bytes.TrimSpace(version)) != r.version() {
		return fmt.Errorf(lang.T("o arquivo baixado não é o Maestro %s"), r.version())
	}
	if err := os.Rename(fresh, exe); err != nil {
		return err
	}
	for name, to := range map[string]string{"maestro.desktop": "applications/maestro.desktop", "maestro.svg": "icons/hicolor/scalable/apps/maestro.svg"} {
		to = filepath.Join(data, to)
		if _, err := os.Stat(to); err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join(tmp, name))
		if err == nil {
			err = os.WriteFile(to, b, 0o644)
		}
		if err != nil {
			log.Print("update: ", err) // the app itself is already the new one
		}
	}
	return nil
}

// unpack takes from the package only the files it is known to have.
func unpack(pack, dir string) error {
	f, err := os.Open(pack)
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	modes := map[string]fs.FileMode{"maestro/maestro": 0o755, "maestro/maestro.desktop": 0o644, "maestro/maestro.svg": 0o644}
	for t := tar.NewReader(z); ; {
		h, err := t.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		mode, known := modes[h.Name]
		if !known || h.Typeflag != tar.TypeReg {
			continue
		}
		out, err := os.OpenFile(filepath.Join(dir, filepath.Base(h.Name)), os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return err
		}
		_, err = io.Copy(out, t)
		if err := errors.Join(err, out.Close()); err != nil {
			return err
		}
	}
}
