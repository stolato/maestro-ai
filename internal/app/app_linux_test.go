package app

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFirstFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "a b.png")
	os.WriteFile(file, []byte("x"), 0o600)
	list := "# copied\r\nhttps://example.com/x\r\nfile://" + strings.ReplaceAll(file, " ", "%20") + "\r\n"
	if got := firstFile([]byte(list)); got != file {
		t.Errorf("got %q, want %q", got, file)
	}
	if got := firstFile([]byte("file:///nowhere\n")); got != "" {
		t.Errorf("a missing file must be skipped, got %q", got)
	}
}

func TestKeepAwake(t *testing.T) {
	if _, err := exec.LookPath("systemd-inhibit"); err != nil {
		t.Skip("no systemd-inhibit")
	}
	held := func() bool {
		out, _ := exec.Command("systemd-inhibit", "--list", "--no-pager").Output()
		return strings.Contains(string(out), "Agentes trabalhando")
	}
	a := &App{}
	a.keepAwake(true)
	for i := 0; i < 20 && !held(); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if !held() {
		t.Skip("logind refused the lock") // as in containers
	}
	a.keepAwake(false)
	for i := 0; i < 20 && held(); i++ {
		time.Sleep(100 * time.Millisecond)
	}
	if held() {
		t.Error("the sleep lock must go when the work ends")
	}
}
