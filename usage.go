package main

import (
	"context"
	"os/exec"
	"regexp"
	"strconv"
	"time"
)

type Limit struct {
	Percent  int   `json:"percent"`
	ResetsAt int64 `json:"resetsAt"` // unix ms, 0 when unknown
}

type Usage struct {
	Session *Limit `json:"session"`
	Week    *Limit `json:"week"`
	Updated int64  `json:"updated"`
}

// shortcut: parses the text of /usage, switch to structured output if the CLI offers it.
var (
	sessionLine = regexp.MustCompile(`(?m)^Current session: (\d+)% used(?:.*resets (.+?) \((.+?)\))?`)
	weekLine    = regexp.MustCompile(`(?m)^Current week \(all models\): (\d+)% used(?:.*resets (.+?) \((.+?)\))?`)
)

func parseLimit(re *regexp.Regexp, text string, now time.Time) *Limit {
	m := re.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	pct, _ := strconv.Atoi(m[1])
	l := &Limit{Percent: pct}
	loc, err := time.LoadLocation(m[3])
	if err != nil {
		return l
	}
	for _, layout := range []string{"Jan 2 at 3:04pm", "Jan 2 at 3pm"} {
		if t, err := time.ParseInLocation(layout, m[2], loc); err == nil {
			t = t.AddDate(now.In(loc).Year(), 0, 0) // the text has no year
			if t.Before(now.AddDate(0, -1, 0)) {
				t = t.AddDate(1, 0, 0)
			}
			l.ResetsAt = t.UnixMilli()
			break
		}
	}
	return l
}

// refreshUsage runs /usage, which spends no tokens. Safe mode skips plugins and hooks: 1s instead of 17s.
func (a *App) refreshUsage() {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "claude", "-p", "/usage", "--safe-mode", "--no-session-persistence").Output()
	now := time.Now()
	u := Usage{parseLimit(sessionLine, string(out), now), parseLimit(weekLine, string(out), now), now.UnixMilli()}
	if err != nil || u.Session == nil {
		return // keep the last good reading; the page shows its time
	}
	a.mu.Lock()
	a.usage = u
	a.mu.Unlock()
}

func (a *App) Usage() Usage {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.usage
}
