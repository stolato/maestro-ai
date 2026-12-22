package app

import "strconv"

// badge is the Dock label: "!" when the user is needed, else how many are working, else nothing.
func badge(working, waiting int) string {
	switch {
	case waiting > 0:
		return "!"
	case working > 0:
		return strconv.Itoa(working)
	}
	return ""
}
