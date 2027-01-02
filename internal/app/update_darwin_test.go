package app

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// fakeApp makes a signed bundle whose program is a copy of /bin/echo.
func fakeApp(t *testing.T, app, version string) {
	t.Helper()
	os.MkdirAll(filepath.Join(app, "Contents", "MacOS"), 0o755)
	os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(`<plist version="1.0"><dict>
<key>CFBundleIdentifier</key><string>test.maestro</string><key>CFBundleExecutable</key><string>Maestro</string>
<key>CFBundlePackageType</key><string>APPL</string><key>CFBundleShortVersionString</key><string>`+version+`</string></dict></plist>`), 0o644)
	for _, c := range [][]string{{"cp", "/bin/echo", filepath.Join(app, "Contents", "MacOS", "Maestro")}, {"codesign", "--force", "--deep", "-s", "-", app}} {
		if out, err := exec.Command(c[0], c[1:]...).CombinedOutput(); err != nil {
			t.Fatalf("%v: %s", c, out)
		}
	}
}

func TestInstall(t *testing.T) {
	dir, src := t.TempDir(), t.TempDir()
	bundle := filepath.Join(dir, "Maestro.app")
	fakeApp(t, bundle, "0.1.0")
	fakeApp(t, filepath.Join(src, "Maestro.app"), "0.2.0")
	dmg := filepath.Join(t.TempDir(), "Maestro.dmg")
	if out, err := exec.Command("hdiutil", "create", "-quiet", "-srcfolder", src, "-volname", "MaestroTest", dmg).CombinedOutput(); err != nil {
		t.Fatalf("hdiutil: %s", out)
	}
	raw, _ := os.ReadFile(dmg)
	good := fmt.Sprintf("sha256:%x", sha256.Sum256(raw))
	tag, digest := "v0.2.0", good
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/Maestro.dmg" {
			w.Write(raw)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"tag_name": tag, "assets": []any{map[string]any{
			"name": "Maestro.dmg", "browser_download_url": srv.URL + "/Maestro.dmg", "digest": digest}}})
	}))
	defer srv.Close()
	a := &App{version: "0.1.0"}
	try := func() (string, error) {
		if err := a.checkUpdate(srv.URL); err != nil {
			t.Fatal(err)
		}
		return install(a.latest, bundle)
	}
	unchanged := func(why string) {
		t.Helper()
		left, _ := os.ReadDir(dir)
		if v, _ := plist(bundle, "CFBundleShortVersionString"); v != "0.1.0" || len(left) != 1 {
			t.Errorf("%s: the app must stay as it was, got %s and %v", why, v, left)
		}
	}

	digest = "sha256:0"
	if _, err := try(); err == nil {
		t.Error("a changed file must be refused")
	}
	unchanged("wrong digest")
	tag, digest = "v0.3.0", good
	if _, err := try(); err == nil {
		t.Error("a file of another version must be refused")
	}
	unchanged("wrong version")

	tag = "v0.2.0"
	tmp, err := try()
	if err != nil {
		t.Fatal(err)
	}
	if a.NewVersion() != "0.2.0" {
		t.Error("the new version must be offered")
	}
	if v, _ := plist(bundle, "CFBundleShortVersionString"); v != "0.2.0" {
		t.Errorf("not replaced: %s", v)
	}
	if v, _ := plist(filepath.Join(tmp, "old.app"), "CFBundleShortVersionString"); v != "0.1.0" {
		t.Error("the old app must be kept until the new one opens")
	}
	if out, _ := exec.Command("hdiutil", "info").Output(); strings.Contains(string(out), dir) {
		t.Error("the DMG is still mounted")
	}
}

func TestPublisher(t *testing.T) {
	for signature, want := range map[string]string{
		"Identifier=x\nAuthority=Developer ID Application: Ana (Lima) (AB12CD34EF)\nAuthority=Apple Root CA\n": "AB12CD34EF",
		"Authority=Apple Development: a@b.c (2WH4H44TC2)\nTeamIdentifier=28ZUT94L43\n":                         "",
		"Signature=adhoc\nTeamIdentifier=not set\n":                                                            "",
	} {
		if got := publisher(signature); got != want {
			t.Errorf("%q, want %q", got, want)
		}
	}
	// The requirement is one codesign understands, and an app without a certificate does not meet it.
	app := filepath.Join(t.TempDir(), "Maestro.app")
	fakeApp(t, app, "0.1.0")
	out, err := exec.Command("codesign", "--verify", `-R=anchor apple generic and certificate leaf[subject.OU] = "AB12CD34EF"`, app).CombinedOutput()
	if err == nil || !strings.Contains(string(out), "requirement") {
		t.Errorf("%v: %s", err, out)
	}
}
