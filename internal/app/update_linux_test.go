package app

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	goruntime "runtime"
	"testing"
)

// pack makes a release package whose program only tells its version.
func pack(program string) []byte {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	t := tar.NewWriter(z)
	for _, f := range [][2]string{{"maestro/maestro", program}, {"maestro/maestro.desktop", "novo"}, {"maestro/maestro.svg", "novo"}, {"../escapou", "x"}, {"maestro/install.sh", "x"}} {
		t.WriteHeader(&tar.Header{Name: f[0], Mode: 0o644, Size: int64(len(f[1])), Typeflag: tar.TypeReg})
		t.Write([]byte(f[1]))
	}
	t.Close()
	z.Close()
	return b.Bytes()
}

func TestInstall(t *testing.T) {
	root := t.TempDir()
	dir, data := filepath.Join(root, "bin"), filepath.Join(root, "share")
	exe, entry := filepath.Join(dir, "maestro"), filepath.Join(data, "applications", "maestro.desktop")
	os.MkdirAll(dir, 0o755)
	os.MkdirAll(filepath.Dir(entry), 0o755)
	os.WriteFile(exe, []byte("antigo"), 0o755)
	os.WriteFile(entry, []byte("antigo"), 0o644)
	raw, digest := []byte{}, ""
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/file" {
			w.Write(raw)
			return
		}
		sum := digest
		if sum == "" {
			sum = fmt.Sprintf("sha256:%x", sha256.Sum256(raw))
		}
		json.NewEncoder(w).Encode(map[string]any{"tag_name": "v0.2.0", "assets": []any{
			map[string]any{"name": "Maestro-0.2.0.dmg", "browser_download_url": srv.URL + "/wrong"},
			map[string]any{"name": "Maestro-0.2.0-linux-" + goruntime.GOARCH + ".tar.gz", "browser_download_url": srv.URL + "/file", "digest": sum}}})
	}))
	defer srv.Close()
	a := &App{version: "0.1.0"}
	try := func() error {
		if err := a.checkUpdate(srv.URL); err != nil {
			t.Fatal(err)
		}
		return install(a.latest, exe, data)
	}
	text := func(f string) string { b, _ := os.ReadFile(f); return string(b) }

	good := "#!/bin/sh\necho 0.2.0\n"
	for _, c := range []struct{ why, program, digest string }{
		{"a changed file", good, "sha256:0"},
		{"another version", "#!/bin/sh\necho 0.3.0\n", ""},
		{"a program that does not run", "#!/bin/sh\nexit 127\n", ""},
	} {
		raw, digest = pack(c.program), c.digest
		if try() == nil {
			t.Errorf("%s must be refused", c.why)
		}
		if left, _ := os.ReadDir(dir); text(exe) != "antigo" || text(entry) != "antigo" || len(left) != 1 {
			t.Errorf("%s: the app must stay as it was, got %q and %v", c.why, text(exe), left)
		}
	}

	raw, digest = pack(good), ""
	if err := try(); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(exe); text(exe) != good || st.Mode().Perm()&0o111 == 0 {
		t.Errorf("not replaced: %q %v", text(exe), st.Mode())
	}
	if text(entry) != "novo" {
		t.Error("the launcher entry must be updated")
	}
	if _, err := os.Stat(filepath.Join(data, "icons")); err == nil {
		t.Error("the icon was not installed: it must not be created")
	}
	left, _ := os.ReadDir(dir)
	if _, err := os.Stat(filepath.Join(dir, "escapou")); err == nil || len(left) != 1 {
		t.Errorf("files left behind: %v", left)
	}

	if os.Getuid() == 0 {
		return
	}
	os.Chmod(dir, 0o555)
	defer os.Chmod(dir, 0o755)
	if err := try(); !errors.Is(err, fs.ErrPermission) {
		t.Errorf("a folder of the system must be told apart: %v", err)
	}
}
