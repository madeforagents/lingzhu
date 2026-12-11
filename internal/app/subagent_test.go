package app

import (
	"context"
	"testing"
	"time"
)

// A subagent runs its task on the configured model and hands back the concluding text.
func TestRunSubagent(t *testing.T) {
	a := newTestApp(t)
	parent := a.current()
	parent.Workspace = t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	report, err := a.runSubagent(ctx, parent, "research the workspace layout")
	if err != nil {
		t.Fatal(err)
	}
	if report != testReply {
		t.Errorf("report %q", report)
	}
}

// The handler refuses cleanly when no model answers the parent.
func TestRunSubagentWithoutModel(t *testing.T) {
	a := New()
	parent := a.current()
	parent.Workspace = t.TempDir()
	if _, err := a.runSubagent(context.Background(), parent, "research"); err == nil {
		t.Error("subagent ran without a model")
	}
}
