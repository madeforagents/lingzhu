package app

import (
	"strings"
	"testing"

	goalcore "lingzhu/internal/assistant/goal"
	"lingzhu/internal/assistant/provider"
)

// The /goal command drives the whole lifecycle without a model.
func TestGoalCommandLifecycle(t *testing.T) {
	a := newTestApp(t)
	a.providers = nil
	a.lastModel = provider.Ref{}
	conv := a.current()
	a.goalCommand(conv, "Ship the release")
	if goal, ok := a.goalFor(conv.ID); !ok || goal.Status != goalcore.StatusActive || goal.Objective != "Ship the release" {
		t.Fatalf("goal %+v ok %v", goal, ok)
	}
	a.goalCommand(conv, "pause")
	if goal, _ := a.goalFor(conv.ID); goal.Status != goalcore.StatusPaused || goal.Reason != "Paused by the user" {
		t.Fatalf("paused goal %+v", goal)
	}
	a.goalCommand(conv, "pause")
	if a.chatErr != a.text.GoalNoActive() {
		t.Errorf("second pause err %q", a.chatErr)
	}
	a.goalCommand(conv, "resume")
	if goal, _ := a.goalFor(conv.ID); goal.Status != goalcore.StatusActive || goal.Rounds != 1 {
		t.Fatalf("resumed goal %+v", goal)
	}
	if !a.runBuiltinCommand(conv, "/goal clear") {
		t.Fatal("/goal clear was not a builtin command")
	}
	if _, ok := a.goalFor(conv.ID); ok {
		t.Error("goal survived clear")
	}
	a.goalCommand(conv, "")
	if a.chatErr != a.text.GoalUsage() {
		t.Errorf("bare /goal err %q", a.chatErr)
	}
	a.goalCommand(conv, strings.Repeat("x", goalcore.MaxObjective+1))
	if a.chatErr != a.text.GoalTooLong() {
		t.Errorf("long objective err %q", a.chatErr)
	}
	if _, ok := a.goalFor(conv.ID); ok {
		t.Error("overlong objective was stored")
	}
}

// A continue verdict advances the round, and repeating the same reason stalls out.
func TestGoalApplyVerdictStalls(t *testing.T) {
	a := newTestApp(t)
	a.providers = nil
	a.lastModel = provider.Ref{}
	conv := a.current()
	goal := goalcore.State{ID: "goal_1", Objective: "ship it", Status: goalcore.StatusActive, Reason: "tests missing"}
	a.setGoal(conv.ID, &goal)
	verdict := goalcore.Verdict{Verdict: "continue", Reason: "tests missing", NextStep: "run go test"}
	for round := 1; round <= goalcore.MaxStalls; round++ {
		current, _ := a.goalFor(conv.ID)
		action := a.applyGoalVerdict(conv, current, verdict, true)
		stored, _ := a.goalFor(conv.ID)
		if round < goalcore.MaxStalls {
			if action != goalActContinue || stored.Rounds != round || stored.Stalls != round {
				t.Fatalf("round %d action %q stored %+v", round, action, stored)
			}
		} else if action != goalActPause || stored.Status != goalcore.StatusPaused {
			t.Fatalf("stall round action %q stored %+v", action, stored)
		}
	}
}

// Done and blocked verdicts settle the goal.
func TestGoalApplyVerdictSettles(t *testing.T) {
	a := newTestApp(t)
	a.providers = nil
	a.lastModel = provider.Ref{}
	conv := a.current()
	goal := goalcore.State{ID: "goal_1", Objective: "ship it", Status: goalcore.StatusActive}
	a.setGoal(conv.ID, &goal)
	if action := a.applyGoalVerdict(conv, goal, goalcore.Verdict{Verdict: "done", Reason: "evidence"}, true); action != goalActDone {
		t.Fatalf("done action %q", action)
	}
	if stored, _ := a.goalFor(conv.ID); stored.Status != goalcore.StatusComplete {
		t.Fatalf("done goal %+v", stored)
	}
	current, _ := a.goalFor(conv.ID)
	current.Status = goalcore.StatusActive
	a.setGoal(conv.ID, &current)
	if action := a.applyGoalVerdict(conv, current, goalcore.Verdict{Verdict: "blocked", Reason: "needs a decision"}, true); action != goalActPause {
		t.Fatalf("blocked action %q", action)
	}
	if stored, _ := a.goalFor(conv.ID); stored.Status != goalcore.StatusPaused || stored.Reason != "needs a decision" {
		t.Fatalf("blocked goal %+v", stored)
	}
}
