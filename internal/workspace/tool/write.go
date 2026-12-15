package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

// Write creates or replaces a file.
type Write struct{}

type writeInput struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func (Write) Name() string { return "write" }

func (Write) Definition() agent.ToolDef {
	return definition("write",
		"Write a file to the local filesystem, overwriting if one exists. Missing parent directories are created automatically. Use this tool to create new files or overwrite existing files. For partial changes, use the edit tool instead.",
		`{"type":"object","properties":{"path":{"type":"string","description":"Path to the file to write to"},"content":{"type":"string","description":"Content to write to the file"}},"required":["path","content"]}`)
}

func (t Write) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in writeInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	info, err := env.resolve(in.Path)
	if err != nil {
		return nil, err
	}
	requests := externalRequest(info)
	return append(requests, permission.Request{
		Action:    "edit",
		Resources: []string{permission.CleanResource(info.display)},
		Save:      []string{permission.CleanResource(info.abs)},
	}), nil
}

func (t Write) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in writeInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	info, err := env.resolve(in.Path)
	if err != nil {
		return agent.ToolResult{}, err
	}
	before := ""
	existed := false
	mode := os.FileMode(0o644)
	if stat, err := os.Stat(info.abs); err == nil && !stat.IsDir() {
		existed = true
		mode = stat.Mode().Perm()
		if data, err := os.ReadFile(info.abs); err == nil {
			before = string(data)
		}
	}
	content := formatGoSource(info.abs, in.Content)
	if err := env.backupFile(info.abs, existed, mode, before); err != nil {
		return agent.ToolResult{}, err
	}
	diff := UnifiedDiff(info.display, before, content)
	reportDiff(ctx, diff)
	if err := os.MkdirAll(filepath.Dir(info.abs), 0o755); err != nil {
		return agent.ToolResult{}, err
	}
	if err := writeFileAtomic(info.abs, []byte(content), mode); err != nil {
		return agent.ToolResult{}, err
	}
	verb := "Created"
	if existed {
		verb = "Wrote"
	}
	return agent.ToolResult{
		Output: fmt.Sprintf("%s file successfully: %s", verb, info.display),
		Diff:   diff,
	}, nil
}
