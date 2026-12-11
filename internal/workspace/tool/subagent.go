package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

// Subagent delegates a task to a fresh read-only conversation and returns what it concludes.
type Subagent struct{}

type subagentInput struct {
	Task        string `json:"task"`
	Description string `json:"description"`
}

func (Subagent) Name() string { return "subagent" }

func (Subagent) Definition() agent.ToolDef {
	return definition("subagent",
		"Delegate a self-contained research task to a subagent running in a fresh conversation with read-only tools (no edits, no shell). It returns its findings as text. Give it a complete, standalone task description; it cannot ask questions and does not see this conversation.",
		`{"type":"object","properties":{"task":{"type":"string","description":"The complete task for the subagent, with any context it needs"},"description":{"type":"string","description":"A short label for the task, shown in the interface"}},"required":["task"]}`)
}

func (t Subagent) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in subagentInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	task := strings.TrimSpace(in.Task)
	if task == "" {
		return nil, fmt.Errorf("task must not be empty")
	}
	return []permission.Request{{
		Action:    "subagent",
		Resources: []string{task},
		Save:      []string{task},
	}}, nil
}

func (t Subagent) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in subagentInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	task := strings.TrimSpace(in.Task)
	if task == "" {
		return agent.ToolResult{}, fmt.Errorf("task must not be empty")
	}
	if env.Subagent == nil {
		return agent.ToolResult{}, fmt.Errorf("subagents are not available in this conversation")
	}
	report, err := env.Subagent(ctx, task)
	if err != nil {
		return agent.ToolResult{}, err
	}
	report = strings.TrimSpace(report)
	if report == "" {
		report = "(the subagent returned no text)"
	}
	return agent.ToolResult{Output: report}, nil
}
