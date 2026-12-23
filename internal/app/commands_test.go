package app

import (
	"slices"
	"testing"
)

func TestParseCommands(t *testing.T) {
	got, err := parseCommands([]byte(`{"type":"system"}
{"type":"control_response","response":{"subtype":"success","response":{"commands":[{"name":"compact","description":"long","menuDescription":"short","argumentHint":"[x]"},{"name":"__internal"},{"name":"p:skill","description":"does"}]}}}
`))
	if want := []Command{{"compact", "[x]", "short"}, {"p:skill", "", "does"}}; err != nil || !slices.Equal(got, want) {
		t.Errorf("got %+v, %v", got, err)
	}
	if _, err := parseCommands([]byte(`{"type":"system"}`)); err == nil {
		t.Error("no answer must be an error")
	}
}
