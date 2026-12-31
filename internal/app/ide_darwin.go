package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
)

func ides() []ide {
	home, _ := os.UserHomeDir()
	out := []ide{}
	for _, folder := range []string{"/Applications", filepath.Join(home, "Applications")} {
		apps, _ := filepath.Glob(filepath.Join(folder, "*.app"))
		for _, app := range apps {
			if args := ideIn(app); args != nil {
				out = append(out, ide{strings.TrimSuffix(filepath.Base(app), ".app"), args})
			}
		}
	}
	return out
}

func ideIn(app string) func(dir, file, line string) []string {
	exists := func(p string) bool { st, err := os.Stat(p); return err == nil && !st.IsDir() }
	inside := filepath.Join(app, "Contents")
	// VS Code and the ones made from it, as Cursor.
	if b, err := os.ReadFile(filepath.Join(inside, "Resources/app/product.json")); err == nil {
		var p struct {
			ApplicationName string `json:"applicationName"`
		}
		json.Unmarshal(b, &p)
		if bin := filepath.Join(inside, "Resources/app/bin", filepath.Base(p.ApplicationName)); exists(bin) {
			return likeCode(bin)
		}
	}
	if bin := filepath.Join(inside, "MacOS/cli"); strings.HasPrefix(filepath.Base(app), "Zed") && exists(bin) {
		return likeZed(bin)
	}
	if bin := filepath.Join(inside, "SharedSupport/bin/subl"); exists(bin) {
		return likeZed(bin)
	}
	if exists(filepath.Join(inside, "Resources/product-info.json")) { // JetBrains
		return func(dir, file, line string) []string {
			return []string{"/usr/bin/open", "-na", app, "--args", "--line", line, file}
		}
	}
	return nil
}
