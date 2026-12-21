package main

import (
	"io/fs"
	"regexp"
	"testing"
)

func TestVersion(t *testing.T) {
	if v := version(); !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(v) {
		t.Errorf("wails.json needs info.productVersion like 1.2.3, got %q", v)
	}
}

func TestAboutIconEmbedded(t *testing.T) {
	if b, err := fs.ReadFile(assets, "frontend/dist/icon.png"); err != nil || len(b) < 1000 {
		t.Fatalf("the About window needs the icon: %v", err)
	}
}
