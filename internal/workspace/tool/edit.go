package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

const editMaxFile = 5 * 1024 * 1024

// Edit replaces exact text in an existing file.
type Edit struct{}

type editInput struct {
	Path       string `json:"path"`
	OldString  string `json:"oldString"`
	NewString  string `json:"newString"`
	ReplaceAll bool   `json:"replaceAll"`
}

func (Edit) Name() string { return "edit" }

func (Edit) Definition() agent.ToolDef {
	return definition("edit",
		"Edit a text file by replacing exact text. By default `oldString` must occur exactly once; set `replaceAll` to replace every occurrence. Use `read` first when the exact text is uncertain.",
		`{"type":"object","properties":{"path":{"type":"string","description":"File to edit"},"oldString":{"type":"string","description":"Exact text to find and replace"},"newString":{"type":"string","description":"Text to replace oldString with (must differ from oldString)"},"replaceAll":{"type":"boolean","description":"Whether to replace every occurrence of oldString. When false, oldString must match exactly once. Defaults to false."}},"required":["path","oldString","newString"]}`)
}

func (t Edit) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in editInput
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

func (t Edit) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in editInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	if in.OldString == "" {
		return agent.ToolResult{}, fmt.Errorf("oldString must not be empty")
	}
	if in.OldString == in.NewString {
		return agent.ToolResult{}, fmt.Errorf("oldString and newString must differ")
	}
	info, err := env.resolve(in.Path)
	if err != nil {
		return agent.ToolResult{}, err
	}
	stat, err := os.Stat(info.abs)
	if err != nil {
		if os.IsNotExist(err) {
			return agent.ToolResult{}, fmt.Errorf("file not found: %s", in.Path)
		}
		return agent.ToolResult{}, err
	}
	if stat.IsDir() {
		return agent.ToolResult{}, fmt.Errorf("path is a directory: %s", in.Path)
	}
	if stat.Size() > editMaxFile {
		return agent.ToolResult{}, fmt.Errorf("file is too large to edit: %s", in.Path)
	}
	data, err := os.ReadFile(info.abs)
	if err != nil {
		return agent.ToolResult{}, err
	}
	before := string(data)
	after, count, err := replaceText(before, in.OldString, in.NewString, in.ReplaceAll)
	if err != nil {
		return agent.ToolResult{}, err
	}
	after = formatGoSource(info.abs, after)
	if err := env.backupFile(info.abs, true, stat.Mode().Perm(), before); err != nil {
		return agent.ToolResult{}, err
	}
	diff := UnifiedDiff(info.display, before, after)
	reportDiff(ctx, diff)
	if err := writeFileAtomic(info.abs, []byte(after), stat.Mode().Perm()); err != nil {
		return agent.ToolResult{}, err
	}
	output := fmt.Sprintf("Edited %s (%d replacement", info.display, count)
	if count != 1 {
		output += "s"
	}
	output += ")"
	return agent.ToolResult{
		Output: output,
		Diff:   diff,
	}, nil
}

// replaceText replaces old with new, tolerating the line endings the file uses when the model sends LF.
func replaceText(source, oldString, newString string, all bool) (string, int, error) {
	crlf := strings.Contains(source, "\r\n") && !strings.Contains(oldString, "\r\n")
	work := source
	oldWork, newWork := oldString, newString
	if crlf {
		work = strings.ReplaceAll(work, "\r\n", "\n")
		oldWork = strings.ReplaceAll(oldWork, "\r\n", "\n")
		newWork = strings.ReplaceAll(newWork, "\r\n", "\n")
	}
	count := strings.Count(work, oldWork)
	if count == 0 {
		return source, 0, fmt.Errorf("oldString was not found")
	}
	if count > 1 && !all {
		return source, 0, fmt.Errorf("oldString matches %d places; add surrounding context or set replaceAll", count)
	}
	replaced := 1
	if all {
		replaced = count
		work = strings.ReplaceAll(work, oldWork, newWork)
	} else {
		work = strings.Replace(work, oldWork, newWork, 1)
	}
	if crlf {
		work = strings.ReplaceAll(work, "\n", "\r\n")
	}
	return work, replaced, nil
}
