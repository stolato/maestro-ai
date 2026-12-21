package main

import (
	"testing"
	"time"
)

func TestParseLimit(t *testing.T) {
	sp, _ := time.LoadLocation("America/Sao_Paulo")
	text := "intro\n\nCurrent session: 24% used · 2h 10m of 5h · resets Dec 21 at 7:50pm (America/Sao_Paulo)\n" +
		"Current week (all models): 21% used · day 4 of 7 · resets Jan 2 at 11pm (America/Sao_Paulo)\nCurrent week (Fable): 0% used"
	now := time.Date(2026, 12, 21, 17, 0, 0, 0, sp)
	s, w := parseLimit(sessionLine, text, now), parseLimit(weekLine, text, now)
	if s == nil || s.Percent != 24 || s.ResetsAt != time.Date(2026, 12, 21, 19, 50, 0, 0, sp).UnixMilli() {
		t.Errorf("session: %+v", s)
	}
	if w == nil || w.Percent != 21 || w.ResetsAt != time.Date(2027, 1, 2, 23, 0, 0, 0, sp).UnixMilli() {
		t.Errorf("week must roll into next year: %+v", w)
	}
	if l := parseLimit(sessionLine, "Current session: 0% used", now); l == nil || l.ResetsAt != 0 {
		t.Errorf("no reset time: %+v", l)
	}
	if l := parseLimit(sessionLine, "API key billing", now); l != nil {
		t.Errorf("no subscription: %+v", l)
	}
}
