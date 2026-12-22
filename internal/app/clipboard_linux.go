package app

import (
	"bufio"
	"bytes"
	"io"
	"net/url"
	"os"
	"os/exec"
	"slices"
	"strings"
)

// clipboardTool reads the clipboard with wl-paste on Wayland and xclip on X11.
type clipboardTool struct{ types, read func(mime string) *exec.Cmd }

func clipboard() (clipboardTool, bool) {
	if os.Getenv("WAYLAND_DISPLAY") != "" {
		if _, err := exec.LookPath("wl-paste"); err == nil {
			return clipboardTool{
				types: func(string) *exec.Cmd { return exec.Command("wl-paste", "--list-types") },
				read:  func(mime string) *exec.Cmd { return exec.Command("wl-paste", "--no-newline", "--type", mime) },
			}, true
		}
	}
	if _, err := exec.LookPath("xclip"); err == nil {
		return clipboardTool{
			types: func(string) *exec.Cmd { return exec.Command("xclip", "-selection", "clipboard", "-t", "TARGETS", "-o") },
			read:  func(mime string) *exec.Cmd { return exec.Command("xclip", "-selection", "clipboard", "-t", mime, "-o") },
		}, true
	}
	return clipboardTool{}, false
}

// readClipboard writes the clipboard to target. kind is "file", with the copied file as source, "image", or empty.
// Without wl-paste or xclip it finds nothing, as with an empty clipboard.
func readClipboard(target string) (kind, source string, err error) {
	tool, ok := clipboard()
	if !ok {
		return "", "", nil
	}
	out, err := tool.types("").Output()
	if err != nil {
		return "", "", nil // empty clipboard
	}
	types := strings.Fields(string(out))
	if slices.Contains(types, "text/uri-list") {
		list, err := tool.read("text/uri-list").Output()
		if err != nil {
			return "", "", err
		}
		if path := firstFile(list); path != "" {
			return "file", path, copyFile(path, target)
		}
	}
	if !slices.Contains(types, "image/png") {
		return "", "", nil
	}
	png, err := tool.read("image/png").Output()
	if err != nil || len(png) == 0 {
		return "", "", err
	}
	return "image", "", os.WriteFile(target, png, 0o600)
}

// firstFile is the first local file in a text/uri-list, empty when there is none.
func firstFile(list []byte) string {
	lines := bufio.NewScanner(bytes.NewReader(list))
	for lines.Scan() {
		line := strings.TrimSpace(lines.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if u, err := url.Parse(line); err == nil && u.Scheme == "file" {
			if st, err := os.Stat(u.Path); err == nil && st.Mode().IsRegular() {
				return u.Path
			}
		}
	}
	return ""
}

// copyFile streams, so a huge file costs no memory before the caller rejects it.
func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(to, os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
