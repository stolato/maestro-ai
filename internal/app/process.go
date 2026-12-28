package app

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/stolato/maestro-ai/internal/claude"
)

// A PM must survive the app being closed or crashing. So it runs in its own session, reads from a named pipe and
// writes to a log file; the next app window finds both in runDir and rebuilds the state by replaying the log.

type proc struct {
	sid     string
	project string // where it runs, which may not be the project on screen
	pid     int
	in      *os.File
	started time.Time
	live    bool // false while replaying what happened before this window
	stopped bool // ended by the app, so its exit is not an error
	busy    bool
	pending []Request
	asked   time.Time // when the last request came
	said    string    // the last text of the PM, which explains what it asks

	ended       time.Time // the last turn, zero before the first
	hold        string    // why the queue must not go on after it
	interrupted bool      // by the user, until the next message
	unchecked   bool      // a turn ended and the project was not checked yet

	stale        bool      // started with settings that changed since
	limitedUntil time.Time // the usage limit stopped it; zero when it did not
}

const pmPrompt = `O usuário acompanha esta conversa por um app que mostra a ferramenta AskUserQuestion como um passo a passo de múltipla escolha. ` +
	`Sempre que precisar de uma decisão ou aprovação dele, use essa ferramenta em vez de listar as perguntas no texto: até 4 perguntas por chamada (se houver mais, faça outra chamada depois), ` +
	`nomes de opção curtos, a consequência de cada opção na descrição e, quando houver, a sua recomendação em primeiro lugar, com "(recomendada)" no nome. ` +
	`Antes de chamar, escreva no texto o contexto necessário para decidir.`

// imagePrompt tells where images can be shown from: ServeHTTP only opens the project and the attachments folder.
func imagePrompt() string {
	return ` O app também mostra imagens (png, jpg, gif, webp e svg) dentro das mensagens. ` +
		`Quando você ou um agente criar uma imagem que interesse ao usuário, mostre-a na resposta com ![descrição](caminho absoluto do arquivo). ` +
		`Só aparecem imagens que estejam no projeto ou em ` + attachmentsDir() + `: salve nessa pasta as que não fizerem parte do projeto, com um nome novo e sem espaços.`
}

func runFile(sid, ext string) string { return filepath.Join(configDir(), "run", sid+ext) }

func (a *App) start(sid, project string) (*proc, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if p := a.procs[sid]; p != nil {
		return p, nil
	}
	if _, open := a.outside[sid]; open {
		return nil, errors.New("esta conversa está aberta em outro lugar (terminal ou IDE); feche-a lá para continuar por aqui")
	}
	settings := a.Settings()
	args := []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--permission-mode", settings.permissionMode(), "--permission-prompt-tool", "stdio", "--add-dir", attachmentsDir(),
		"--append-system-prompt", pmPrompt + imagePrompt()}
	if m := settings.Model; m != "" {
		args = append(args, "--model", m)
	}
	if _, err := os.Stat(filepath.Join(claude.TranscriptDir(project), sid+".jsonl")); err == nil {
		args = append(args, "--resume", sid)
	} else {
		args = append(args, "--session-id", sid)
	}
	for _, dir := range []string{attachmentsDir(), filepath.Dir(runFile(sid, ""))} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
	}
	if err := os.WriteFile(runFile(sid, ".dir"), []byte(project), 0o600); err != nil {
		return nil, err
	}
	os.Remove(runFile(sid, ".in"))
	if err := syscall.Mkfifo(runFile(sid, ".in"), 0o600); err != nil {
		return nil, err
	}
	// Read-write on purpose: the pipe never reaches EOF when the app goes away.
	in, err := os.OpenFile(runFile(sid, ".in"), os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	out, err := os.OpenFile(runFile(sid, ".log"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		in.Close()
		return nil, err
	}
	defer out.Close()
	stderr, err := os.OpenFile(runFile(sid, ".err"), os.O_CREATE|os.O_TRUNC|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		in.Close()
		return nil, err
	}
	defer stderr.Close()
	cmd := exec.Command("claude", args...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = project, in, out, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	p := &proc{sid: sid, project: project, in: in, started: time.Now(), live: true}
	if err := cmd.Start(); err != nil {
		in.Close()
		return nil, err
	}
	p.pid = cmd.Process.Pid
	go cmd.Wait() // reap it, or it would look alive after exiting
	if err := os.WriteFile(runFile(sid, ".pid"), []byte(strconv.Itoa(p.pid)), 0o600); err != nil {
		cmd.Process.Kill()
		in.Close()
		return nil, err
	}
	a.procs[sid] = p
	delete(a.errs, sid)
	go a.follow(p, 0)
	return p, nil
}

// attach reconnects to the PMs left running by a previous window.
func (a *App) attach() {
	files, _ := filepath.Glob(runFile("*", ".pid"))
	for _, f := range files {
		sid := strings.TrimSuffix(filepath.Base(f), ".pid")
		raw, _ := os.ReadFile(f)
		pid, _ := strconv.Atoi(string(raw))
		// The system reuses pids: check that this one is still our PM.
		cmdline, _ := exec.Command("ps", "-o", "command=", "-p", strconv.Itoa(pid)).Output()
		st, err := os.Stat(f)
		log, err2 := os.Stat(runFile(sid, ".log"))
		if pid <= 0 || err != nil || err2 != nil || !strings.Contains(string(cmdline), sid) {
			removeRunFiles(sid)
			continue
		}
		in, err := os.OpenFile(runFile(sid, ".in"), os.O_RDWR, 0)
		if err != nil {
			continue
		}
		p := &proc{sid: sid, project: a.runningIn(sid, pid), pid: pid, in: in, started: st.ModTime()}
		a.mu.Lock()
		a.procs[sid] = p
		a.mu.Unlock()
		go a.follow(p, log.Size())
	}
}

// runningIn tells the project of a PM left running. Versions before the project menu did not write it down.
func (a *App) runningIn(sid string, pid int) string {
	if b, err := os.ReadFile(runFile(sid, ".dir")); err == nil {
		return string(b)
	}
	if dir, err := os.Readlink(fmt.Sprintf("/proc/%d/cwd", pid)); err == nil { // Linux only
		return dir
	}
	return a.project
}

func removeRunFiles(sid string) {
	for _, ext := range []string{".in", ".log", ".err", ".pid", ".dir"} {
		os.Remove(runFile(sid, ext))
	}
}

func (p *proc) alive() bool { return syscall.Kill(p.pid, 0) == nil }

// follow reads the log until the process ends. The first replay bytes are history.
func (a *App) follow(p *proc, replay int64) {
	defer p.in.Close()
	f, err := os.Open(runFile(p.sid, ".log"))
	if err == nil {
		defer f.Close()
		r := bufio.NewReader(f)
		var line []byte
		var read int64
		for {
			alive := p.alive() // checked before reading, so the last lines are not lost
			part, err := r.ReadBytes('\n')
			line, read = append(line, part...), read+int64(len(part))
			if err == nil {
				a.handle(p, line)
				line = line[:0]
			}
			if read >= replay {
				a.mu.Lock()
				p.live = true
				a.mu.Unlock()
			}
			if err != nil {
				if err != io.EOF || !alive {
					break
				}
				time.Sleep(150 * time.Millisecond)
			}
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.procs, p.sid)
	if !p.stopped {
		stderr, _ := os.ReadFile(runFile(p.sid, ".err"))
		a.errs[p.sid] = strings.TrimSpace("O processo do Claude terminou.\n" + string(stderr))
		a.tell(p, a.errs[p.sid], true)
	}
	removeRunFiles(p.sid)
}

func (a *App) handle(p *proc, line []byte) {
	var d struct {
		Type      string `json:"type"`
		Subtype   string `json:"subtype"`
		RequestID string `json:"request_id"`
		Result    string `json:"result"`
		Parent    string `json:"parent_tool_use_id"` // set on what agents say
		Message   struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
		IsError   bool `json:"is_error"`
		RateLimit struct {
			Status   string `json:"status"`
			ResetsAt int64  `json:"resetsAt"`
		} `json:"rate_limit_info"`
		Request struct {
			Subtype  string         `json:"subtype"`
			ToolName string         `json:"tool_name"`
			AgentID  string         `json:"agent_id"`
			Input    map[string]any `json:"input"`
		} `json:"request"`
	}
	if json.Unmarshal(line, &d) != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case d.Type == "assistant" && d.Parent == "":
		var blocks []struct{ Type, Text string }
		json.Unmarshal(d.Message.Content, &blocks)
		for _, b := range blocks {
			if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
				p.said = b.Text
			}
		}
	case d.Type == "control_request" && d.Request.Subtype == "can_use_tool":
		r := Request{d.RequestID, d.Request.ToolName, d.Request.AgentID, d.Request.Input}
		p.pending, p.asked = append(p.pending, r), time.Now()
		if p.live {
			go a.notifyRequest(p, r)
		}
	case d.Type == "control_cancel_request", d.Type == "app_answered":
		p.take(d.RequestID)
	case d.Type == "app_sent", d.Type == "system" && d.Subtype == "init": // init also comes when a finished agent wakes the PM
		p.busy = true
		if d.Type == "app_sent" {
			p.limitedUntil, p.hold, p.interrupted, p.said = time.Time{}, "", false, ""
		}
	case d.Type == "rate_limit_event":
		p.limitedUntil = time.Time{}
		if d.RateLimit.Status == "rejected" && d.RateLimit.ResetsAt > 0 {
			p.limitedUntil = time.Unix(d.RateLimit.ResetsAt, 0)
		}
	case d.Type == "result":
		p.busy, p.ended = false, time.Now()
		p.hold = holdAfter(d.Subtype == "success" && !d.IsError, p.interrupted, d.Result)
		if d.IsError && p.limitedUntil.IsZero() && limitText.MatchString(d.Result) && a.usage.Session != nil && a.usage.Session.ResetsAt > 0 {
			p.limitedUntil = time.UnixMilli(a.usage.Session.ResetsAt)
		}
		if p.live && d.Subtype == "success" && d.Result != "" {
			p.unchecked = true
			a.tell(p, d.Result, false)
			go a.notify(p, boss(p.project)+" respondeu", d.Result)
		} else if p.live && d.IsError && !p.interrupted && p.limitedUntil.IsZero() {
			a.tell(p, d.Result, true)
		}
	}
}

func (p *proc) take(id string) (Request, bool) {
	for i, r := range p.pending {
		if r.ID == id {
			p.pending = append(p.pending[:i:i], p.pending[i+1:]...)
			return r, true
		}
	}
	return Request{}, false
}

func (p *proc) write(v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = p.in.Write(append(b, '\n'))
	return err
}

// note records in the log what the app did, so the next window replays it too.
func (p *proc) note(v map[string]any) error {
	f, err := os.OpenFile(runFile(p.sid, ".log"), os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewEncoder(f).Encode(v)
}

func (p *proc) control(request map[string]any) error {
	return p.write(map[string]any{"type": "control_request", "request_id": fmt.Sprint(time.Now().UnixNano()), "request": request})
}

// Send delivers a message to the PM, starting or resuming its process when needed.
func (a *App) Send(sid, text string) error {
	return a.sendIn(sid, a.Project(), text)
}

// sendIn is told the project, used when the PM is not running: the conversation may not be of the one on screen.
func (a *App) sendIn(sid, project, text string) error {
	a.mu.Lock()
	p := a.procs[sid]
	if p != nil {
		project = p.project
	}
	if p != nil && a.restartIfStale(p) {
		p = nil
	}
	a.mu.Unlock()
	if p == nil {
		if err := a.refreshOutside(); err != nil {
			return err
		}
		var err error
		if p, err = a.start(sid, project); err != nil {
			return err
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	p.busy = true
	if err := p.note(map[string]any{"type": "app_sent"}); err != nil {
		return err
	}
	return p.write(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": text}})
}

// Answer resolves a pending request. answers is used only by AskUserQuestion: question -> chosen label.
func (a *App) Answer(sid, reqID string, allow bool, answers map[string]string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.procs[sid]
	if p == nil {
		return errors.New("o processo do Claude não está mais rodando")
	}
	r, ok := p.take(reqID)
	if !ok {
		return nil // already cancelled by the PM
	}
	res := map[string]any{"behavior": "deny", "message": "O usuário negou."}
	if r.Tool == "AskUserQuestion" {
		res["message"] = "O usuário prefere responder pelo chat. Encerre o turno e espere a mensagem dele."
	}
	if allow {
		if len(answers) > 0 {
			r.Input["answers"] = answers
		}
		res = map[string]any{"behavior": "allow", "updatedInput": r.Input}
	}
	if err := p.write(map[string]any{"type": "control_response",
		"response": map[string]any{"subtype": "success", "request_id": reqID, "response": res}}); err != nil {
		return err
	}
	return p.note(map[string]any{"type": "app_answered", "request_id": reqID})
}

// Interrupt stops the PM's current turn; the conversation can continue.
func (a *App) Interrupt(sid string) error {
	a.mu.Lock()
	if p := a.procs[sid]; p != nil {
		p.interrupted = true
	}
	a.mu.Unlock()
	return a.controlPM(sid, map[string]any{"subtype": "interrupt"})
}

// StopAgent stops one subagent. The PM is told and can resume it later.
func (a *App) StopAgent(sid, agentID string) error {
	return a.controlPM(sid, map[string]any{"subtype": "stop_task", "task_id": agentID})
}

func (a *App) controlPM(sid string, request map[string]any) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if p := a.procs[sid]; p != nil {
		return p.control(request)
	}
	return nil
}

// releaseIdle ends the PMs with nothing to do and leaves the others working.
func (a *App) releaseIdle() {
	a.mu.Lock()
	defer a.mu.Unlock()
	for sid, p := range a.procs {
		// Not live yet: its state is still being replayed, so it only looks idle.
		if !p.live || p.busy || len(p.pending) > 0 || a.working(p) {
			continue
		}
		p.stopped = true
		syscall.Kill(p.pid, syscall.SIGTERM)
		removeRunFiles(sid)
	}
}
