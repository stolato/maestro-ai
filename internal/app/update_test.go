package app

import "testing"

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		v, than string
		want    bool
	}{{"0.2.0", "0.1.9", true}, {"0.10.0", "0.9.0", true}, {"1.0.0", "0.9.9", true}, {"0.2.0", "0.2.0", false},
		{"0.1.9", "0.2.0", false}, {"", "0.2.0", false}, {"0.3.0-beta", "0.2.0", false}} {
		if newer(c.v, c.than) != c.want {
			t.Errorf("newer(%q, %q) must be %v", c.v, c.than, c.want)
		}
	}
}
