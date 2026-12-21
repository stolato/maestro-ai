package app

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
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
		return errors.New("esta já é a versão mais nova")
	}
	if !a.updating.TryLock() {
		return errors.New("a atualização já está em andamento")
	}
	defer a.updating.Unlock()
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(exe))) // X.app/Contents/MacOS/X
	a.mu.Lock()
	r := a.latest
	a.mu.Unlock()
	tmp, err := install(r, bundle)
	if err != nil {
		return fmt.Errorf("não consegui atualizar: %w", err)
	}
	// This process has to end before the new one opens.
	reopen := exec.Command("/bin/sh", "-c", `while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; rm -rf "$2"; open -n "$3"`,
		"sh", strconv.Itoa(os.Getpid()), tmp, bundle)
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

func plist(bundle, key string) (string, error) {
	return run("/usr/bin/plutil", "-extract", key, "raw", filepath.Join(bundle, "Contents", "Info.plist"))
}

// install puts the release in the place of bundle. The caller removes the returned folder, which holds the old app.
func install(r release, bundle string) (string, error) {
	if !strings.HasSuffix(bundle, ".app") || strings.Contains(bundle, "/AppTranslocation/") || strings.HasPrefix(bundle, "/Volumes/") {
		return "", errors.New("mova o Maestro para a pasta Aplicativos e abra de lá")
	}
	// Beside the app: a rename only works inside the same disk.
	tmp, err := os.MkdirTemp(filepath.Dir(bundle), ".maestro-update-")
	if err != nil {
		return "", err
	}
	done := false
	defer func() {
		if !done {
			os.RemoveAll(tmp)
		}
	}()
	dmg, fresh, old := filepath.Join(tmp, "new.dmg"), filepath.Join(tmp, "new.app"), filepath.Join(tmp, "old.app")
	if err := download(r, dmg); err != nil {
		return "", err
	}
	if err := unpack(dmg, fresh); err != nil {
		return "", err
	}
	if _, err := run("/usr/bin/codesign", "--verify", "--deep", "--strict", fresh); err != nil {
		return "", err
	}
	id, err := plist(bundle, "CFBundleIdentifier")
	if err != nil {
		return "", err
	}
	newID, _ := plist(fresh, "CFBundleIdentifier")
	version, _ := plist(fresh, "CFBundleShortVersionString")
	if newID != id || version != r.version() {
		return "", fmt.Errorf("o arquivo baixado não é o Maestro %s", r.version())
	}
	if err := keepSignature(bundle, fresh); err != nil {
		return "", err
	}
	if err := os.Rename(bundle, old); err != nil {
		return "", err
	}
	if err := os.Rename(fresh, bundle); err != nil {
		if back := os.Rename(old, bundle); back != nil {
			log.Print("update: ", back)
			done = true // the old app is in there
			return "", fmt.Errorf("%w; o app anterior ficou em %s", err, old)
		}
		return "", err
	}
	done = true
	return tmp, nil
}

func download(r release, file string) error {
	for _, asset := range r.Assets {
		if !strings.HasSuffix(asset.Name, ".dmg") {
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
			return errors.New("o arquivo baixado está incompleto ou foi alterado")
		}
		return f.Close()
	}
	return errors.New("a versão nova não tem um DMG")
}

func unpack(dmg, app string) error {
	mount := dmg + ".mount"
	if _, err := run("/usr/bin/hdiutil", "attach", dmg, "-nobrowse", "-readonly", "-mountpoint", mount); err != nil {
		return err
	}
	defer run("/usr/bin/hdiutil", "detach", mount, "-force")
	_, err := run("/usr/bin/ditto", filepath.Join(mount, "Maestro.app"), app)
	return err
}

var identity = regexp.MustCompile(`\b[0-9A-F]{40}\b`)

// keepSignature signs the new app with this Mac's certificate if the current one was, because macOS refuses
// notifications to apps without one. Releases that already come with a certificate are left alone.
func keepSignature(current, fresh string) error {
	hasTeam := func(app string) bool {
		out, err := run("/usr/bin/codesign", "-dv", app)
		return err == nil && strings.Contains(out, "TeamIdentifier=") && !strings.Contains(out, "TeamIdentifier=not set")
	}
	if !hasTeam(current) || hasTeam(fresh) {
		return nil
	}
	found, _ := run("/usr/bin/security", "find-identity", "-v", "-p", "codesigning")
	id := identity.FindString(found)
	if id == "" {
		return nil
	}
	_, err := run("/usr/bin/codesign", "--force", "--deep", "-s", id, fresh)
	return err
}
