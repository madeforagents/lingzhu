package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

const gitTimeout = 30 * time.Second

// Git reports repository state: working tree status, a diff, recent commits, or branches. It only reads.
type Git struct{}

type gitInput struct {
	Action string   `json:"action"`
	Staged bool     `json:"staged"`
	Limit  int      `json:"limit"`
	Paths  []string `json:"paths"`
}

func (Git) Name() string { return "git" }

func (Git) Definition() agent.ToolDef {
	return definition("git",
		"Read git state in the workspace: status, diff, log or branch. It never changes the repository; use shell for anything that writes. `paths` limits the output to those files or folders.",
		`{"type":"object","properties":{"action":{"type":"string","enum":["status","diff","log","branch"],"description":"What to read"},"staged":{"type":"boolean","description":"For diff: show staged changes instead of unstaged ones"},"limit":{"type":"integer","description":"For log: how many commits, defaults to 20, capped at 100"},"paths":{"type":"array","items":{"type":"string"},"description":"Optional files or folders to limit the output to"}},"required":["action"]}`)
}

func (t Git) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in gitInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	if _, err := gitArgs(in, env); err != nil {
		return nil, err
	}
	return []permission.Request{{
		Action:    "git",
		Resources: []string{in.Action},
		Save:      []string{in.Action},
	}}, nil
}

func (t Git) Run(parent context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in gitInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	args, err := gitArgs(in, env)
	if err != nil {
		return agent.ToolResult{}, err
	}
	ctx, cancel := context.WithTimeout(parent, gitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat", "PAGER=cat")
	buf := &cappedBuffer{limit: 200 * 1024}
	progress := newProgressThrottle(ctx)
	writer := &shellProgress{buf: buf, progress: progress}
	cmd.Stdout = writer
	cmd.Stderr = writer
	runErr := cmd.Run()
	output := buf.String()
	if runErr != nil {
		if ctx.Err() != nil {
			output += fmt.Sprintf("\n(git timed out after %s)", gitTimeout)
		} else if exitErr, ok := runErr.(*exec.ExitError); ok {
			output += fmt.Sprintf("\n(exit code %d)", exitErr.ExitCode())
		} else {
			return agent.ToolResult{}, runErr
		}
	}
	return agent.ToolResult{Output: strings.TrimSpace(output)}, nil
}

// gitArgs builds the read-only git invocation for an action, resolving any paths against the workspace.
func gitArgs(in gitInput, env Env) ([]string, error) {
	if env.Workspace == "" {
		return nil, fmt.Errorf("no workspace is open")
	}
	var args []string
	switch strings.ToLower(strings.TrimSpace(in.Action)) {
	case "status":
		args = []string{"status", "--short", "--branch"}
	case "diff":
		args = []string{"diff"}
		if in.Staged {
			args = append(args, "--cached")
		}
	case "log":
		limit := in.Limit
		if limit <= 0 {
			limit = 20
		}
		if limit > 100 {
			limit = 100
		}
		args = []string{"log", "--oneline", fmt.Sprintf("-n%d", limit)}
	case "branch":
		args = []string{"branch", "-vv"}
	default:
		return nil, fmt.Errorf("unknown git action %q: use status, diff, log or branch", in.Action)
	}
	args = append([]string{"-C", env.Workspace}, args...)
	if len(in.Paths) > 0 {
		args = append(args, "--")
		for _, value := range in.Paths {
			info, err := env.resolve(value)
			if err != nil {
				return nil, err
			}
			if info.outside {
				return nil, fmt.Errorf("path is outside the workspace: %s", value)
			}
			args = append(args, info.display)
		}
	}
	return args, nil
}
