package app

import (
	"context"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
)

// goalJudgeFake answers every request with one canned reply.
type goalJudgeFake struct {
	reply string
	calls int
}

func (m *goalJudgeFake) Stream(_ context.Context, _ []agent.Message, _ []agent.ToolDef) (<-chan agent.Chunk, error) {
	m.calls++
	ch := make(chan agent.Chunk, 1)
	ch <- agent.Chunk{Text: m.reply}
	close(ch)
	return ch, nil
}

// The reviewer answer is read out of fences and surrounding prose, and only known verdicts count.
func TestParseGoalVerdict(t *testing.T) {
	verdict, ok := parseGoalVerdict("Here is my call:\n```json\n{\"verdict\":\"continue\",\"reason\":\"tests missing\",\"next_step\":\"run go test\"}\n```")
	if !ok || verdict.Verdict != "continue" || verdict.NextStep != "run go test" {
		t.Errorf("verdict %+v ok %v", verdict, ok)
	}
	for _, text := range []string{"no json here", `{"verdict":"shrug","reason":"x"}`, "{"} {
		if _, ok := parseGoalVerdict(text); ok {
			t.Errorf("parsed %q", text)
		}
	}
}

// The judge retries once when its answer is unusable or waits with nothing running.
func TestJudgeGoal(t *testing.T) {
	conv := &agent.Conversation{Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "ship it", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "tests pass", Done: true},
	}}
	goal := goalState{Objective: "ship it", Status: goalActive}
	model := &goalJudgeFake{reply: `{"verdict":"done","reason":"tests pass"}`}
	verdict, err := judgeGoal(context.Background(), model, conv, goal, nil)
	if err != nil || verdict.Verdict != "done" {
		t.Fatalf("verdict %+v err %v", verdict, err)
	}
	waiter := &goalJudgeFake{reply: `{"verdict":"wait","reason":"server"}`}
	if _, err := judgeGoal(context.Background(), waiter, conv, goal, nil); err == nil {
		t.Fatal("wait with no shells judged")
	}
	if waiter.calls != 2 {
		t.Errorf("wait retries %d, want 2", waiter.calls)
	}
}

// The /goal command drives the whole lifecycle without a model.
func TestGoalCommandLifecycle(t *testing.T) {
	a := newTestApp(t)
	a.providers = nil
	a.lastModel = provider.Ref{}
	conv := a.current()
	a.goalCommand(conv, "Ship the release")
	if goal, ok := a.goalFor(conv.ID); !ok || goal.Status != goalActive || goal.Objective != "Ship the release" {
		t.Fatalf("goal %+v ok %v", goal, ok)
	}
	a.goalCommand(conv, "pause")
	if goal, _ := a.goalFor(conv.ID); goal.Status != goalPaused || goal.Reason != "Paused by the user" {
		t.Fatalf("paused goal %+v", goal)
	}
	a.goalCommand(conv, "pause")
	if a.chatErr != a.text.GoalNoActive() {
		t.Errorf("second pause err %q", a.chatErr)
	}
	a.goalCommand(conv, "resume")
	if goal, _ := a.goalFor(conv.ID); goal.Status != goalActive || goal.Rounds != 1 {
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
	a.goalCommand(conv, strings.Repeat("x", goalMaxObjective+1))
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
	goal := goalState{ID: "goal_1", Objective: "ship it", Status: goalActive, Reason: "tests missing"}
	a.setGoal(conv.ID, &goal)
	verdict := goalVerdict{Verdict: "continue", Reason: "tests missing", NextStep: "run go test"}
	for round := 1; round <= goalMaxStalls; round++ {
		current, _ := a.goalFor(conv.ID)
		action := a.applyGoalVerdict(conv, current, verdict, true)
		stored, _ := a.goalFor(conv.ID)
		if round < goalMaxStalls {
			if action != goalActContinue || stored.Rounds != round || stored.Stalls != round {
				t.Fatalf("round %d action %q stored %+v", round, action, stored)
			}
		} else if action != goalActPause || stored.Status != goalPaused {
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
	goal := goalState{ID: "goal_1", Objective: "ship it", Status: goalActive}
	a.setGoal(conv.ID, &goal)
	if action := a.applyGoalVerdict(conv, goal, goalVerdict{Verdict: "done", Reason: "evidence"}, true); action != goalActDone {
		t.Fatalf("done action %q", action)
	}
	if stored, _ := a.goalFor(conv.ID); stored.Status != goalComplete {
		t.Fatalf("done goal %+v", stored)
	}
	current, _ := a.goalFor(conv.ID)
	current.Status = goalActive
	a.setGoal(conv.ID, &current)
	if action := a.applyGoalVerdict(conv, current, goalVerdict{Verdict: "blocked", Reason: "needs a decision"}, true); action != goalActPause {
		t.Fatalf("blocked action %q", action)
	}
	if stored, _ := a.goalFor(conv.ID); stored.Status != goalPaused || stored.Reason != "needs a decision" {
		t.Fatalf("blocked goal %+v", stored)
	}
}

// Tool use since the last kickoff counts as progress toward the goal.
func TestGoalUsedTools(t *testing.T) {
	conv := &agent.Conversation{Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleNotice, Text: "kickoff", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "looking", Done: true},
		{ID: 3, Role: agent.RoleAssistant, Text: "ran it", Done: true, ToolCalls: []agent.ToolCall{{ID: "c1", Name: "shell"}}},
	}}
	if !goalUsedTools(conv, goalState{LastRound: 1}) {
		t.Error("tool call after kickoff missed")
	}
	if goalUsedTools(conv, goalState{LastRound: 3}) {
		t.Error("no messages after kickoff counted as progress")
	}
}
