package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/workspace/job"
)

// CancelOutcome is how cancelling one piece of background work ends.
type CancelOutcome uint8

// The outcomes a cancellation can report.
const (
	OutcomeMissing CancelOutcome = iota
	OutcomeFinished
	OutcomeCancelled
)

// Cancel stops background work by the id it was started or reported under.
type Cancel struct{}

type cancelInput struct {
	IDs []string `json:"ids"`
}

func (Cancel) Name() string { return "cancel" }

func (Cancel) Definition() agent.ToolDef {
	return definition("cancel",
		"Cancel background work by id: a background shell command's shell ID or a background subagent's sessionID, as reported when the work started. A cancelled unit sends no background result afterwards; this call's result is the last word on it. Work that already finished, or belongs to another conversation, is reported as such.",
		`{"type":"object","properties":{"ids":{"type":"array","description":"Ids of the background work to cancel.","items":{"type":"string"},"minItems":1}},"required":["ids"]}`)
}

func (t Cancel) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	if _, err := cancelIDs(input); err != nil {
		return nil, err
	}
	return nil, nil
}

func (t Cancel) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	ids, err := cancelIDs(input)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if env.Jobs == nil && env.CancelSubagent == nil {
		return agent.ToolResult{}, fmt.Errorf("cancel is not available in this conversation")
	}
	lines := make([]string, 0, len(ids))
	for _, id := range ids {
		if err := ctx.Err(); err != nil {
			return agent.ToolResult{}, err
		}
		outcome := OutcomeMissing
		if env.Jobs != nil {
			switch env.Jobs.StopQuiet(id, env.ConversationID, "cancelled by the assistant") {
			case job.CancelStopped:
				outcome = OutcomeCancelled
			case job.CancelFinished:
				outcome = OutcomeFinished
			}
		}
		if outcome == OutcomeMissing && env.CancelSubagent != nil {
			outcome = env.CancelSubagent(id)
		}
		lines = append(lines, cancelOutcomeLine(id, outcome))
	}
	return agent.ToolResult{Output: strings.Join(lines, "\n")}, nil
}

// cancelIDs reads a cancel call's ids, trimmed and de-duplicated in order.
func cancelIDs(input json.RawMessage) ([]string, error) {
	var in cancelInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	var ids []string
	seen := map[string]bool{}
	for _, id := range in.IDs {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		ids = append(ids, id)
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("ids must contain at least one id")
	}
	return ids, nil
}

// cancelOutcomeLine says how cancelling one id ended.
func cancelOutcomeLine(id string, outcome CancelOutcome) string {
	switch outcome {
	case OutcomeCancelled:
		return fmt.Sprintf("Cancelled %s.", id)
	case OutcomeFinished:
		return fmt.Sprintf("%s had already finished.", id)
	default:
		return fmt.Sprintf("No running background work with id %s.", id)
	}
}
