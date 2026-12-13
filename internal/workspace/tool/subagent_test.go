package tool

import (
	"context"
	"strings"
	"testing"
)

// The tool forwards its task to the handler and reports the reply; without a handler it refuses.
func TestSubagentTool(t *testing.T) {
	env := testEnv(t)
	handler := func(_ context.Context, req SubagentRequest) (string, error) {
		return "report on " + req.Task, nil
	}
	env.Subagent = handler
	out := runTool(t, Subagent{}, env, subagentInput{Task: "the layout", Description: "layout"}).Output
	if out != "report on the layout" {
		t.Errorf("output %q", out)
	}
	requests, err := (Subagent{}).Requests([]byte(`{"task":"the layout"}`), env)
	if err != nil || len(requests) != 1 || requests[0].Action != "subagent" {
		t.Errorf("requests %+v err %v", requests, err)
	}
	env.Subagent = nil
	if _, err := (Subagent{}).Run(context.Background(), []byte(`{"task":"x"}`), env); err == nil || !strings.Contains(err.Error(), "not available") {
		t.Errorf("unhandled subagent err %v", err)
	}
	// Plan mode still offers the subagent: reading is its whole job.
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.SetPlanMode(true)
	runtime.SetSubagentHandler(handler)
	for _, def := range runtime.Tools() {
		if def.Name == "subagent" {
			return
		}
	}
	t.Error("plan mode hides the subagent")
}
