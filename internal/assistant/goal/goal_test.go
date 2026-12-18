package goal

import (
	"context"
	"testing"

	"lingzhu/internal/assistant/agent"
)

type judgeFake struct {
	reply string
	calls int
}

func (m *judgeFake) Stream(_ context.Context, _ []agent.Message, _ []agent.ToolDef) (<-chan agent.Chunk, error) {
	m.calls++
	ch := make(chan agent.Chunk, 1)
	ch <- agent.Chunk{Text: m.reply}
	close(ch)
	return ch, nil
}

// The reviewer answer is read out of fences and surrounding prose, and only known verdicts count.
func TestParseVerdict(t *testing.T) {
	verdict, ok := ParseVerdict("Here is my call:\n```json\n{\"verdict\":\"continue\",\"reason\":\"tests missing\",\"next_step\":\"run go test\"}\n```")
	if !ok || verdict.Verdict != "continue" || verdict.NextStep != "run go test" {
		t.Errorf("verdict %+v ok %v", verdict, ok)
	}
	for _, text := range []string{"no json here", `{"verdict":"shrug","reason":"x"}`, "{"} {
		if _, ok := ParseVerdict(text); ok {
			t.Errorf("parsed %q", text)
		}
	}
}

// The judge retries once when its answer is unusable or waits with nothing running.
func TestJudge(t *testing.T) {
	conv := &agent.Conversation{Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "ship it", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "tests pass", Done: true},
	}}
	state := State{Objective: "ship it", Status: StatusActive}
	model := &judgeFake{reply: `{"verdict":"done","reason":"tests pass"}`}
	verdict, err := Judge(context.Background(), model, conv, state, nil)
	if err != nil || verdict.Verdict != "done" {
		t.Fatalf("verdict %+v err %v", verdict, err)
	}
	waiter := &judgeFake{reply: `{"verdict":"wait","reason":"server"}`}
	if _, err := Judge(context.Background(), waiter, conv, state, nil); err == nil {
		t.Fatal("wait with no shells judged")
	}
	if waiter.calls != 2 {
		t.Errorf("wait retries %d, want 2", waiter.calls)
	}
}

// Tool use since the last kickoff counts as progress toward the goal.
func TestUsedTools(t *testing.T) {
	conv := &agent.Conversation{Messages: []*agent.Message{
		{ID: 1, Role: agent.RoleNotice, Text: "kickoff", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "looking", Done: true},
		{ID: 3, Role: agent.RoleAssistant, Text: "ran it", Done: true, ToolCalls: []agent.ToolCall{{ID: "c1", Name: "shell"}}},
	}}
	if !UsedTools(conv, State{LastRound: 1}) {
		t.Error("tool call after kickoff missed")
	}
	if UsedTools(conv, State{LastRound: 3}) {
		t.Error("no messages after kickoff counted as progress")
	}
}

// Loading saved goals pauses active ones from a previous launch.
func TestTrackerLoadPausesActive(t *testing.T) {
	var tracker Tracker
	paused := tracker.Load(map[uint64]State{
		1: {ID: "a", Objective: "work", Status: StatusActive},
		2: {ID: "b", Objective: "done", Status: StatusComplete},
	})
	if !paused {
		t.Fatal("active goal was not paused")
	}
	state, ok := tracker.Get(1)
	if !ok || state.Status != StatusPaused || state.Reason == "" {
		t.Errorf("loaded active goal %+v", state)
	}
	if state, _ := tracker.Get(2); state.Status != StatusComplete {
		t.Errorf("completed goal changed: %+v", state)
	}
}
