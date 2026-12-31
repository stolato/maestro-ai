package app

import "os/exec"

func ides() []ide {
	out := []ide{}
	add := func(bin, name string, args func(string) func(dir, file, line string) []string) {
		if p, err := exec.LookPath(bin); err == nil {
			out = append(out, ide{name, args(p)})
		}
	}
	jetBrains := func(bin string) func(dir, file, line string) []string {
		return func(dir, file, line string) []string { return []string{bin, "--line", line, file} }
	}
	add("code", "VS Code", likeCode)
	add("codium", "VSCodium", likeCode)
	add("cursor", "Cursor", likeCode)
	add("windsurf", "Windsurf", likeCode)
	add("zed", "Zed", likeZed)
	add("subl", "Sublime Text", likeZed)
	add("idea", "IntelliJ IDEA", jetBrains)
	add("webstorm", "WebStorm", jetBrains)
	add("goland", "GoLand", jetBrains)
	add("pycharm", "PyCharm", jetBrains)
	add("phpstorm", "PhpStorm", jetBrains)
	return out
}
