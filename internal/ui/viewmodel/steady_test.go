package viewmodel

import (
	"testing"
	"time"
)

// A quick thought between two calls never shows; a settled one shows once dwell allows.
func TestSteadyHoldsQuickActivity(t *testing.T) {
	t0 := time.Unix(1000, 0)
	working := TurnView{Kind: TurnWorking, Live: true}
	thinking := TurnView{Kind: TurnThinking, Live: true}
	state, changed := SteadyState{}.Step(working, t0)
	if !changed || state.Shown != working || !state.Since.Equal(t0) {
		t.Fatalf("initial %+v changed %v", state, changed)
	}
	state, changed = state.Step(thinking, t0.Add(100*time.Millisecond))
	if changed || state.Shown != working || !state.Held {
		t.Fatalf("quick thought showed %+v changed %v", state, changed)
	}
	state, changed = state.Step(working, t0.Add(150*time.Millisecond))
	if changed || state.Shown != working || state.Held {
		t.Fatalf("turning back did not clear the wait %+v changed %v", state, changed)
	}
	state, changed = state.Step(thinking, t0.Add(200*time.Millisecond))
	if changed || !state.Held || !state.Due().Equal(t0.Add(StatusDwell)) {
		t.Fatalf("settling %+v due %v changed %v", state, state.Due(), changed)
	}
	state, changed = state.Step(thinking, t0.Add(StatusDwell-time.Millisecond))
	if changed || state.Shown != working {
		t.Fatalf("showed before dwell %+v changed %v", state, changed)
	}
	state, changed = state.Step(thinking, t0.Add(StatusDwell))
	if !changed || state.Shown != thinking || !state.Since.Equal(t0.Add(StatusDwell)) {
		t.Fatalf("dwell did not show thinking %+v changed %v", state, changed)
	}
}

// Waits on the user and retries show at once, and live work clears immediately.
func TestSteadyUrgentAndImmediate(t *testing.T) {
	t0 := time.Unix(2000, 0)
	working := TurnView{Kind: TurnWorking, Live: true}
	approval := TurnView{Kind: TurnWaitingApproval, Live: true}
	state, _ := SteadyState{}.Step(working, t0)
	state, changed := state.Step(approval, t0.Add(10*time.Millisecond))
	if !changed || state.Shown != approval {
		t.Fatalf("approval waited %+v changed %v", state, changed)
	}
	retry := TurnView{Kind: TurnRetrying, Live: true, RetryAttempt: 1}
	state, changed = state.Step(retry, t0.Add(20*time.Millisecond))
	if !changed || state.Shown != retry {
		t.Fatalf("retry waited %+v changed %v", state, changed)
	}
	done := TurnView{Kind: TurnIdle, Outcome: TurnOutcomeSucceeded}
	state, changed = state.Step(done, t0.Add(30*time.Millisecond))
	if !changed || state.Shown != done || state.Held {
		t.Fatalf("end waited %+v changed %v", state, changed)
	}
}
