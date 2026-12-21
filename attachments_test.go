package main

import (
	"encoding/base64"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestSaveAttachment(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	a := &App{}
	seen := map[string]bool{}
	for _, name := range []string{"Captura de Tela às 10.00.png", "../../evil.png", "image.png", "image.png"} {
		p, err := a.SaveAttachment(name, base64.StdEncoding.EncodeToString([]byte("img")))
		if err != nil {
			t.Fatal(err)
		}
		if b, _ := os.ReadFile(p); string(b) != "img" || filepath.Dir(p) != attachmentsDir() || seen[p] {
			t.Errorf("%s saved as %s", name, p)
		}
		seen[p] = true
		w := httptest.NewRecorder()
		r := httptest.NewRequest("GET", "/", nil)
		r.URL.Path = "/attachment/" + filepath.Base(p)
		if a.ServeHTTP(w, r); w.Code != 200 || w.Body.String() != "img" {
			t.Errorf("preview of %s: %d", p, w.Code)
		}
	}
}
