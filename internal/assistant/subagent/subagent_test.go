package subagent

import (
	"strings"
	"testing"
)

// Children are kept for follow-ups, dropped with their parent, and busy children refuse a second run.
func TestRegistryChildren(t *testing.T) {
	registry := NewRegistry()
	child := registry.NewChild(1, "sub_1")
	if child == nil || registry.Child(1, "sub_1") != child || registry.Child(2, "sub_1") != nil {
		t.Fatal("child lookup failed")
	}
	if _, err := registry.Take(1, "sub_1"); err == nil {
		t.Fatal("busy child was taken")
	}
	registry.FinishRun("sub_1")
	if taken, err := registry.Take(1, "sub_1"); err != nil || taken != child {
		t.Fatalf("take idle child: %v %v", taken, err)
	}
	if children := registry.ChildrenFor(1); len(children) != 1 || children[0].ID != "sub_1" {
		t.Errorf("children %+v", children)
	}
	registry.DropChildren(1)
	if registry.Child(1, "sub_1") != nil {
		t.Error("child survived parent drop")
	}
}

// Cancelling a background run marks it quiet and records it as finished afterwards.
func TestRegistryBackground(t *testing.T) {
	registry := NewRegistry()
	cancelled := false
	rec := &Background{
		ID: "sub_bg", ParentID: 1, Cancel: func() { cancelled = true },
	}
	registry.Track(rec)
	if !registry.RunningFor(1) || registry.RunningFor(2) {
		t.Error("running check wrong")
	}
	if got := registry.Cancel(1, "sub_bg"); got != OutcomeCancelled || !rec.Quiet || !cancelled {
		t.Fatalf("cancel: outcome %v quiet %v cancelled %v", got, rec.Quiet, cancelled)
	}
	if !registry.Finish(rec) {
		t.Error("finish did not report quiet run")
	}
	if registry.RunningFor(1) {
		t.Error("finished run still running")
	}
	if got := registry.Cancel(1, "sub_bg"); got != OutcomeFinished {
		t.Errorf("second cancel outcome %v", got)
	}
	if got := registry.Cancel(2, "sub_bg"); got != OutcomeMissing {
		t.Errorf("foreign cancel outcome %v", got)
	}
	if id := NewID(); !strings.HasPrefix(id, "sub_") {
		t.Errorf("id %q", id)
	}
}
