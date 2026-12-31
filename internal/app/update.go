package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/stolato/maestro-ai/internal/lang"
)

const latestReleaseURL = "https://api.github.com/repos/stolato/maestro-ai/releases/latest"

type release struct {
	Tag    string `json:"tag_name"`
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

func (r release) version() string { return strings.TrimPrefix(r.Tag, "v") }

var httpClient = http.Client{Timeout: 10 * time.Minute}

func get(url string) (*http.Response, error) {
	res, err := httpClient.Get(url)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("%s: %s", url, res.Status)
	}
	return res, nil
}

func (a *App) checkUpdate(url string) error {
	res, err := get(url)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var r release
	if err := json.NewDecoder(res.Body).Decode(&r); err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.latest = r
	return nil
}

var versionFormat = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

// newer compares versions like 1.2.3; anything else is never newer.
func newer(v, than string) bool {
	a, b := versionFormat.FindStringSubmatch(v), versionFormat.FindStringSubmatch(than)
	if a == nil || b == nil {
		return false
	}
	for i := 1; i <= 3; i++ {
		x, _ := strconv.Atoi(a[i])
		y, _ := strconv.Atoi(b[i])
		if x != y {
			return x > y
		}
	}
	return false
}

// NewVersion is the version that can be installed, empty if this one is the latest.
func (a *App) NewVersion() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	if v := a.latest.version(); newer(v, a.version) {
		return v
	}
	return ""
}

// Update installs the latest release over this app and reopens it. PMs at work are not interrupted.
func (a *App) Update() error {
	if a.NewVersion() == "" {
		return lang.Error("esta já é a versão mais nova")
	}
	if !a.updating.TryLock() {
		return lang.Error("a atualização já está em andamento")
	}
	defer a.updating.Unlock()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	a.mu.Lock()
	r := a.latest
	a.mu.Unlock()
	reopen, err := a.replace(r, exe)
	if err != nil {
		return fmt.Errorf(lang.T("não consegui atualizar: %w"), err)
	}
	// This process has to end before the new one opens.
	reopen.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := reopen.Start(); err != nil {
		return err
	}
	runtime.Quit(a.ctx)
	return nil
}

func run(name string, args ...string) (string, error) {
	out, err := exec.Command(name, args...).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("%s: %w: %s", filepath.Base(name), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

// download saves the file of the release with this ending, if it is the one GitHub has.
func download(r release, ending, file string) error {
	for _, asset := range r.Assets {
		if !strings.HasSuffix(asset.Name, ending) {
			continue
		}
		res, err := get(asset.URL)
		if err != nil {
			return err
		}
		defer res.Body.Close()
		f, err := os.Create(file)
		if err != nil {
			return err
		}
		defer f.Close()
		sum := sha256.New()
		if _, err := io.Copy(io.MultiWriter(f, sum), res.Body); err != nil {
			return err
		}
		if got := fmt.Sprintf("sha256:%x", sum.Sum(nil)); got != asset.Digest {
			return lang.Error("o arquivo baixado está incompleto ou foi alterado")
		}
		return f.Close()
	}
	return lang.Error("a versão nova não tem um arquivo para este sistema")
}
