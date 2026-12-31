// Package lang translates what the app says. The texts are written in Portuguese, which is also the key of their translations.
package lang

import "sync/atomic"

// Another language is a map like english, one more entry here and in main.js, and an option in index.html.
var languages = map[string]map[string]string{"en": english}

var current atomic.Pointer[map[string]string]

// Set chooses the language, by the code the page uses. One without translations is Portuguese.
func Set(code string) {
	texts := languages[code]
	current.Store(&texts)
}

// T gives a text, or a format for fmt, in the chosen language.
func T(text string) string {
	if texts := current.Load(); texts != nil {
		if s, ok := (*texts)[text]; ok {
			return s
		}
	}
	return text
}

// Error is an error with a fixed text, translated when it is shown.
type Error string

func (e Error) Error() string { return T(string(e)) }
