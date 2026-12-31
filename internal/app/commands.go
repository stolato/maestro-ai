package app

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"

	"github.com/stolato/maestro-ai/internal/lang"
)

// Command is a command or skill of Claude Code, called by typing / and its name.
type Command struct {
	Name string `json:"name"`
	Hint string `json:"hint"` // its arguments
	Text string `json:"text"`
}

// Commands lists what the PM accepts in the project on screen. It asks Claude Code without calling the model.
func (a *App) Commands() ([]Command, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// Hooks and MCP servers are left out: they are slow and may act on the project.
	cmd := exec.CommandContext(ctx, "claude", "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose",
		"--no-session-persistence", "--strict-mcp-config", "--settings", `{"disableAllHooks":true}`)
	cmd.Dir = a.Project()
	cmd.Stdin = strings.NewReader(`{"type":"control_request","request_id":"commands","request":{"subtype":"initialize"}}` + "\n")
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf(lang.T("não consegui listar os comandos do Claude Code: %w"), err)
	}
	return parseCommands(out)
}

func parseCommands(out []byte) ([]Command, error) {
	for _, line := range bytes.Split(out, []byte("\n")) {
		var d struct {
			Type     string `json:"type"`
			Response struct {
				Response struct {
					Commands []struct {
						Name            string `json:"name"`
						Description     string `json:"description"`
						MenuDescription string `json:"menuDescription"`
						ArgumentHint    string `json:"argumentHint"`
					} `json:"commands"`
				} `json:"response"`
			} `json:"response"`
		}
		if json.Unmarshal(line, &d) != nil || d.Type != "control_response" {
			continue
		}
		list := []Command{}
		for _, c := range d.Response.Response.Commands {
			if !strings.HasPrefix(c.Name, "__") { // internal to Claude Code
				list = append(list, Command{c.Name, c.ArgumentHint, cmp.Or(c.MenuDescription, c.Description)})
			}
		}
		return list, nil
	}
	return nil, lang.Error("o Claude Code não informou os comandos")
}
