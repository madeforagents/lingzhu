package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

// Skill loads one skill's full instructions by id.
type Skill struct{}

type skillInput struct {
	ID string `json:"id"`
}

func (Skill) Name() string { return "skill" }

func (Skill) Definition() agent.ToolDef {
	return definition("skill",
		"Load a skill's full instructions by id when the task matches one of the available skills. Paths in the skill are relative to its base directory. Supporting files sit beside its SKILL.md and can be read with the read tool.",
		`{"type":"object","properties":{"id":{"type":"string","description":"The skill id from the available skills list"}},"required":["id"]}`)
}

func (t Skill) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in skillInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		return nil, fmt.Errorf("id must not be empty")
	}
	return []permission.Request{{
		Action:    "skill",
		Resources: []string{id},
		Save:      []string{id},
	}}, nil
}

func (t Skill) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in skillInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	id := strings.TrimSpace(in.ID)
	if id == "" {
		return agent.ToolResult{}, fmt.Errorf("id must not be empty")
	}
	if env.Skill == nil {
		return agent.ToolResult{}, fmt.Errorf("skills are not available in this conversation")
	}
	text, ok := env.Skill(id)
	if !ok {
		return agent.ToolResult{}, fmt.Errorf("unknown skill %q", id)
	}
	return agent.ToolResult{Output: text}, nil
}
