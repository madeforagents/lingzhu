package tool

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"lingzhu/internal/assistant/agent"
)

const (
	maxBatchCalls     = 20
	maxBatchCallLines = 200
	maxBatchCallBytes = 8 * 1024
)

type batchInput struct {
	Calls []batchCall `json:"calls"`
}

type batchCall struct {
	Tool  string          `json:"tool"`
	Input json.RawMessage `json:"input"`
}

// batchBlocked are tools a batch call cannot contain: itself, ones waiting on the user, one loading tools, and a nested model turn.
var batchBlocked = map[string]bool{"batch": true, "question": true, "subagent": true, "tool_search": true, "request_secret": true}

// batchDefinition is the schema and guidance for running a sequence of tool calls in one call.
func batchDefinition() agent.ToolDef {
	return definition("batch",
		`Run a sequence of tool calls in one call, in order; later calls see what earlier calls did, and the numbered results come back together. A failed call reports its error and the rest still run. Calls cannot include batch, question or subagent.`,
		`{"type":"object","properties":{"calls":{"type":"array","description":"Tool calls to run in order, at most 20.","items":{"type":"object","properties":{"tool":{"type":"string","description":"Tool name, e.g. read, grep, edit or shell."},"input":{"type":"object","description":"Arguments for the tool, as its own schema defines them."}},"required":["tool"]}}},"required":["calls"]}`)
}

// executeBatch runs a batch call's tools in order under the batch call's ID and returns their numbered results.
func (r *Runtime) executeBatch(ctx context.Context, call agent.ToolCall) (agent.ToolResult, error) {
	var in batchInput
	if err := decode(json.RawMessage(call.Arguments), &in); err != nil {
		return agent.ToolResult{}, err
	}
	if len(in.Calls) == 0 {
		return agent.ToolResult{}, errors.New("calls must contain at least one tool call")
	}
	if len(in.Calls) > maxBatchCalls {
		return agent.ToolResult{}, fmt.Errorf("calls must contain at most %d tool calls", maxBatchCalls)
	}
	env := r.envFor(call.ID)
	var out strings.Builder
	var diffs []string
	var images []string
	truncated := false
	for i, sub := range in.Calls {
		if err := ctx.Err(); err != nil {
			return batchPartial(out.String(), diffs, err)
		}
		name := strings.TrimSpace(sub.Tool)
		label := fmt.Sprintf("[%d/%d] %s", i+1, len(in.Calls), name)
		if name == "" {
			fmt.Fprintf(&out, "[%d/%d]: error: tool name must not be empty\n\n", i+1, len(in.Calls))
			continue
		}
		if batchBlocked[name] {
			fmt.Fprintf(&out, "%s: error: %s cannot run inside batch\n\n", label, name)
			continue
		}
		result, err := r.runCall(ctx, agent.ToolCall{ID: call.ID, Name: name, Arguments: string(sub.Input)}, env)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				return batchPartial(out.String(), diffs, ctxErr)
			}
			fmt.Fprintf(&out, "%s: error: %s\n\n", label, err)
			continue
		}
		body := result.Output
		if strings.TrimSpace(body) == "" {
			body = "(no output)"
		}
		body, cut := clipBatchBody(body)
		if cut || result.Truncated {
			truncated = true
		}
		fmt.Fprintf(&out, "%s: ok\n%s\n\n", label, body)
		if result.Diff != "" {
			diffs = append(diffs, result.Diff)
		}
		if len(result.Images) > 0 {
			images = append(images, result.Images...)
		} else if result.Image != "" {
			images = append(images, result.Image)
		}
	}
	combined := agent.ToolResult{
		Output:    strings.TrimRight(out.String(), "\n"),
		Diff:      strings.Join(diffs, "\n"),
		Truncated: truncated,
	}
	if len(images) > 0 {
		combined.Image = images[0]
		combined.Images = images
	}
	return r.clip(combined), nil
}

// batchPartial returns the results completed before the batch stopped.
func batchPartial(out string, diffs []string, err error) (agent.ToolResult, error) {
	return agent.ToolResult{Output: strings.TrimRight(out, "\n"), Diff: strings.Join(diffs, "\n")}, err
}

// clipBatchBody keeps one batch call's output within the per-call limits, preserving a shell result marker after the cut.
func clipBatchBody(text string) (string, bool) {
	body, tail := splitShellTail(text)
	if body == "" {
		return text, false
	}
	totalLines := countLines(body)
	if totalLines <= maxBatchCallLines && len(body) <= maxBatchCallBytes {
		return text, false
	}
	head, headLines := clipText(body, maxBatchCallLines, maxBatchCallBytes)
	var b strings.Builder
	b.WriteString(strings.TrimRight(head, "\r\n"))
	fmt.Fprintf(&b, "\n(output truncated: showing %d of %d lines)", headLines, totalLines)
	if tail != "" {
		b.WriteString("\n")
		b.WriteString(tail)
	}
	return b.String(), true
}
