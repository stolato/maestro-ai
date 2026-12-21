package main

import (
	"regexp"
	"testing"
)

func TestVersion(t *testing.T) {
	if v := (&App{}).Version(); !regexp.MustCompile(`^\d+\.\d+\.\d+$`).MatchString(v) {
		t.Errorf("wails.json needs info.productVersion like 1.2.3, got %q", v)
	}
}
