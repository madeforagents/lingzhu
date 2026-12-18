package app

import (
	"context"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	subagentcore "lingzhu/internal/assistant/subagent"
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

// Cancelling a background subagent stops it quietly; afterwards its id reads as finished, and strangers' as missing.
func TestCancelBackgroundSubagent(t *testing.T) {
	a := newTestApp(t)
	parent := a.current()
	cancelled := false
	rec := &subagentcore.Background{
		ID: "sub_quiet", ParentID: parent.ID, Description: "look", Task: "look around",
		Cancel: func() { cancelled = true },
	}
	a.subagents.Track(rec)
	if got := a.cancelSubagent(parent, rec.ID); got != tool.OutcomeCancelled {
		t.Fatalf("cancel outcome %v", got)
	}
	if !cancelled || !rec.Quiet {
		t.Fatalf("cancelled %v quiet %v", cancelled, rec.Quiet)
	}
	a.subagentDone(rec, "", context.Canceled)
	for _, m := range parent.Messages {
		if m.Role == agent.RoleNotice {
			t.Errorf("quiet cancel still reported a notice %q", m.Text)
		}
	}
	if got := a.cancelSubagent(parent, rec.ID); got != tool.OutcomeFinished {
		t.Errorf("second cancel outcome %v, want finished", got)
	}
	other := &agent.Conversation{ID: parent.ID + 1}
	if got := a.cancelSubagent(other, rec.ID); got != tool.OutcomeMissing {
		t.Errorf("foreign cancel outcome %v, want missing", got)
	}
	if got := a.cancelSubagent(parent, "sub_unknown"); got != tool.OutcomeMissing {
		t.Errorf("unknown cancel outcome %v, want missing", got)
	}
}

// A foreground subagent names its session, and passing that session continues the same conversation.
func TestSubagentFollowUp(t *testing.T) {
	a := newTestApp(t)
	parent := a.current()
	parent.Workspace = t.TempDir()
	handler := a.subagentHandler(parent)
	out, err := handler(context.Background(), tool.SubagentRequest{Task: "first look"})
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(out, "sessionID: ")
	if !ok {
		t.Fatalf("reply %q names no session", out)
	}
	id, _, _ := strings.Cut(rest, ")")
	child := a.subagents.Child(parent.ID, id)
	if child == nil {
		t.Fatalf("no child kept under %s", id)
	}
	before := len(child.Messages)
	out, err = handler(context.Background(), tool.SubagentRequest{Task: "and then?", SessionID: id})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "sessionID: "+id) {
		t.Errorf("follow-up reply %q", out)
	}
	if len(child.Messages) <= before {
		t.Error("follow-up did not continue the same conversation")
	}
	other := &agent.Conversation{ID: parent.ID + 1}
	if _, err := a.subagentHandler(other)(context.Background(), tool.SubagentRequest{Task: "borrowed", SessionID: id}); err == nil {
		t.Error("another conversation continued the subagent")
	}
	if _, err := handler(context.Background(), tool.SubagentRequest{Task: "lost", SessionID: "sub_missing"}); err == nil {
		t.Error("unknown session continued")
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

// runSubagent sends one task to a fresh child conversation that can only read, and waits for its last reply.
func (a *App) runSubagent(parentCtx context.Context, parent *agent.Conversation, task string, report func(string)) (string, error) {
	id := subagentcore.NewID()
	child := a.subagents.NewChild(parent.ID, id)
	text, err := a.continueSubagent(parentCtx, parent, task, report, child)
	a.subagents.FinishRun(id)
	return text, err
}
