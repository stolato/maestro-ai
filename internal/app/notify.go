package app

import (
	"fmt"
	"log"
	"path/filepath"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/stolato/maestro-ai/internal/claude"
	"github.com/stolato/maestro-ai/internal/lang"
)

// SetFocused is called by the page: no notification while the user is looking at the app.
func (a *App) SetFocused(focused bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.focused = focused
}

func (a *App) setupNotifications() {
	if err := runtime.InitializeNotifications(a.ctx); err != nil {
		log.Print("notifications: ", err)
		return
	}
	runtime.OnNotificationResponse(a.ctx, func(r runtime.NotificationResult) {
		runtime.WindowShow(a.ctx)
		if sid, ok := r.Response.UserInfo["sid"].(string); ok {
			runtime.EventsEmit(a.ctx, "open", sid, r.Response.UserInfo["project"])
		}
	})
	if _, err := runtime.RequestNotificationAuthorization(a.ctx); err != nil {
		log.Print("notifications: ", err)
	}
}

// CanNotify is asked every time, because the user can change it in System Settings.
func (a *App) CanNotify() bool {
	ok, err := runtime.CheckNotificationAuthorization(a.ctx)
	return ok && err == nil
}

// notify also tells the page, which shows it when another conversation is on screen.
func (a *App) notify(p *proc, title, body string) {
	if a.ctx == nil {
		return
	}
	title = filepath.Base(p.project) + ": " + title
	if r := []rune(body); len(r) > 160 {
		body = string(r[:160]) + "…"
	}
	data := map[string]any{"sid": p.sid, "project": p.project}
	runtime.EventsEmit(a.ctx, "notice", map[string]any{"sid": p.sid, "project": p.project, "title": title, "body": body})
	a.mu.Lock()
	focused := a.focused
	a.mu.Unlock()
	if focused || !a.CanNotify() {
		return
	}
	err := runtime.SendNotification(a.ctx, runtime.NotificationOptions{
		ID: time.Now().Format(time.RFC3339Nano), Title: title, Body: body, Data: data,
	})
	if err != nil {
		log.Print("notifications: ", err)
	}
}

func (a *App) notifyRequest(p *proc, r Request) {
	a.bounce()
	a.mu.Lock()
	dir := a.sessionDir(p.sid)
	a.mu.Unlock()
	who := asker(dir, boss(p.project), r)
	if r.Tool == "AskUserQuestion" {
		body := lang.T("Abra o app para responder.")
		if qs, _ := r.Input["questions"].([]any); len(qs) > 0 {
			if q, _ := qs[0].(map[string]any); q != nil {
				body = fmt.Sprint(q["question"])
			}
		}
		a.notify(p, who+lang.T(" precisa de uma decisão"), body)
		return
	}
	a.notify(p, who+lang.T(" precisa de você"), lang.T("Quer usar ")+r.Tool+claude.ToolDetail(r.Input))
}
