package app

import (
	"os/exec"
	"strings"
)

// clipboardScript writes the clipboard to the file given as argument: a copied file is copied, a picture is saved
// as PNG. It prints what it did, or nothing when the clipboard holds neither.
const clipboardScript = `on run argv
	set target to item 1 of argv
	try
		set source to POSIX path of (the clipboard as «class furl»)
		do shell script "cp " & quoted form of source & " " & quoted form of target
		return "file:" & source
	end try
	try
		set png to the clipboard as «class PNGf»
	on error
		return ""
	end try
	set f to open for access (POSIX file target) with write permission
	set eof f to 0
	write png to f
	close access f
	return "image:"
end run`

// readClipboard writes the clipboard to target. kind is "file", with the copied file as source, "image", or empty.
func readClipboard(target string) (kind, source string, err error) {
	out, err := exec.Command("osascript", "-e", clipboardScript, target).Output()
	kind, source, _ = strings.Cut(strings.TrimSpace(string(out)), ":")
	return kind, source, err
}
