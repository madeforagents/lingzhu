package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/permission"
)

const (
	shellDefaultTimeout = 120 * time.Second
	shellMaxTimeout     = 600 * time.Second
	shellMaxOutput      = 128 * 1024
)

// Shell runs a command in the workspace.
type Shell struct{}

type shellInput struct {
	Command string `json:"command"`
	Workdir string `json:"workdir"`
	Timeout int    `json:"timeout"`
}

func (Shell) Name() string { return "shell" }

func (Shell) Definition() agent.ToolDef {
	return definition("shell",
		"Execute a shell command and return its output. Commands run in the workspace. Quote file paths containing spaces or special characters. Prefer dedicated tools over shell commands when possible. Non-zero exits are returned as output, not as tool errors.",
		`{"type":"object","properties":{"command":{"type":"string","description":"Shell command string to execute"},"workdir":{"type":"string","description":"Working directory to execute the command in. Defaults to the workspace. When possible, avoid changing directories in the command and set the working directory here instead."},"timeout":{"type":"integer","description":"Optional timeout in milliseconds (default 120000, capped at 600000)"}},"required":["command"]}`)
}

func (t Shell) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in shellInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	command := strings.TrimSpace(in.Command)
	if command == "" {
		return nil, fmt.Errorf("command must not be empty")
	}
	var requests []permission.Request
	if strings.TrimSpace(in.Workdir) != "" {
		info, err := env.resolve(in.Workdir)
		if err != nil {
			return nil, err
		}
		requests = append(requests, externalRequest(info)...)
	}
	return append(requests, permission.Request{
		Action:    "shell",
		Resources: []string{command},
		Save:      []string{command},
	}), nil
}

func (t Shell) Run(parent context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in shellInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	command := strings.TrimSpace(in.Command)
	if command == "" {
		return agent.ToolResult{}, fmt.Errorf("command must not be empty")
	}
	dir := env.Workspace
	if strings.TrimSpace(in.Workdir) != "" {
		info, err := env.resolve(in.Workdir)
		if err != nil {
			return agent.ToolResult{}, err
		}
		dir = info.abs
	}
	timeout := shellDefaultTimeout
	if in.Timeout > 0 {
		timeout = time.Duration(in.Timeout) * time.Millisecond
		if timeout > shellMaxTimeout {
			timeout = shellMaxTimeout
		}
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "sh", "-c", command)
	}
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LINGZHU_SESSION_ID="+env.SessionID)
	out := &cappedBuffer{limit: shellMaxOutput}
	cmd.Stdout = out
	cmd.Stderr = out
	runErr := cmd.Run()
	text := out.String()
	if ctx.Err() == context.DeadlineExceeded {
		if text != "" && !strings.HasSuffix(text, "\n") {
			text += "\n"
		}
		text += fmt.Sprintf("(command timed out after %s)", timeout)
		return agent.ToolResult{Output: text}, nil
	}
	if runErr != nil {
		if exit, ok := runErr.(*exec.ExitError); ok {
			if text != "" && !strings.HasSuffix(text, "\n") {
				text += "\n"
			}
			text += fmt.Sprintf("(exit code %d)", exit.ExitCode())
			return agent.ToolResult{Output: text}, nil
		}
		return agent.ToolResult{}, runErr
	}
	if text == "" {
		text = "(no output)"
	}
	return agent.ToolResult{Output: text}, nil
}
