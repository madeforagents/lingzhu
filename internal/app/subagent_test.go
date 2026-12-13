package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/workspace/tool"
)

// A subagent runs its task on the configured model and hands back the concluding text.
func TestRunSubagent(t *testing.T) {
	a := newTestApp(t)
	parent := a.current()
	parent.Workspace = t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	report, err := a.runSubagent(ctx, parent, "research the workspace layout", nil)
	if err != nil {
		t.Fatal(err)
	}
	if report != testReply {
		t.Errorf("report %q", report)
	}
}

// A background subagent returns at once and its report wakes the parent when it lands.
func TestBackgroundSubagent(t *testing.T) {
	a := newTestApp(t)
	parent := a.current()
	parent.Workspace = t.TempDir()
	out, err := a.subagentHandler(parent)(context.Background(), tool.SubagentRequest{
		Task: "research", Description: "research", Background: true, CallID: "call_1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "background") {
		t.Errorf("immediate reply %q", out)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		found := false
		for _, m := range parent.Messages {
			if m.Role == agent.RoleNotice {
				found = true
			}
		}
		if found {
			return
		}
		if time.Now().After(deadline) {
			for _, m := range parent.Messages {
				t.Logf("role %v text %q parts %+v", m.Role, m.Text, m.Parts)
			}
			t.Fatal("background subagent never reported")
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// The activity line names the child's last tool call.
func TestSubagentActivityLine(t *testing.T) {
	m := &agent.Message{Parts: []agent.Part{
		{Type: agent.PartTool, Tool: "read", Input: `{"path":"a.go"}`},
		{Type: agent.PartText, Text: "done"},
	}}
	if line := subagentActivityLine(m); !strings.Contains(line, "read") || !strings.Contains(line, "a.go") {
		t.Errorf("line %q", line)
	}
	if line := subagentActivityLine(&agent.Message{}); line != "" {
		t.Errorf("empty message line %q", line)
	}
}

// The handler refuses cleanly when no model answers the parent.
func TestRunSubagentWithoutModel(t *testing.T) {
	a := New()
	parent := a.current()
	parent.Workspace = t.TempDir()
	if _, err := a.runSubagent(context.Background(), parent, "research", nil); err == nil {
		t.Error("subagent ran without a model")
	}
}
