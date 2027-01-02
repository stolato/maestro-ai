package app

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/stolato/maestro-ai/internal/lang"
)

// replace puts the release in the place of this app, and returns the command that opens it when this process ends.
func (a *App) replace(r release, exe string) (*exec.Cmd, error) {
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(exe))) // X.app/Contents/MacOS/X
	tmp, err := install(r, bundle)
	if err != nil {
		return nil, err
	}
	return exec.Command("/bin/sh", "-c", `while kill -0 "$1" 2>/dev/null; do sleep 0.2; done; rm -rf "$2"; open -n "$3"`,
		"sh", strconv.Itoa(os.Getpid()), tmp, bundle), nil
}

func plist(bundle, key string) (string, error) {
	return run("/usr/bin/plutil", "-extract", key, "raw", filepath.Join(bundle, "Contents", "Info.plist"))
}

// install puts the release in the place of bundle. The caller removes the returned folder, which holds the old app.
func install(r release, bundle string) (string, error) {
	if !strings.HasSuffix(bundle, ".app") || strings.Contains(bundle, "/AppTranslocation/") || strings.HasPrefix(bundle, "/Volumes/") {
		return "", lang.Error("mova o Maestro para a pasta Aplicativos e abra de lá")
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
	if err := download(r, ".dmg", dmg); err != nil {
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
		return "", fmt.Errorf(lang.T("o arquivo baixado não é o Maestro %s"), r.version())
	}
	out, _ := run("/usr/bin/codesign", "-dvv", bundle)
	if team := publisher(out); team != "" {
		if _, err := run("/usr/bin/codesign", "--verify", "-R=anchor apple generic and certificate leaf[subject.OU] = \""+team+"\"", fresh); err != nil {
			return "", lang.Error("a versão nova não foi assinada por quem fez este app")
		}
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
			return "", fmt.Errorf(lang.T("%w; o app anterior ficou em %s"), err, old)
		}
		return "", err
	}
	done = true
	return tmp, nil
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

var developerID = regexp.MustCompile(`(?m)^Authority=Developer ID Application: .*\(([0-9A-Z]{10})\)$`)

// publisher gives the team that signed an app for other people's Macs, from what codesign tells. From then on only
// that team can update it. Empty for an app signed just for this Mac, or not signed.
func publisher(signature string) string {
	if m := developerID.FindStringSubmatch(signature); m != nil {
		return m[1]
	}
	return ""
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
