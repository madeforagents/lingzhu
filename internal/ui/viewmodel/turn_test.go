package viewmodel

import (
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/locales"
)

// The timeline derives one phase from conversation state and app-owned waits.
func TestDeriveTurnView(t *testing.T) {
	text := locales.In("en")
	busy := func(message *agent.Message) *agent.Conversation {
		return &agent.Conversation{Messages: []*agent.Message{message}}
	}
	cases := []struct {
		name    string
		conv    *agent.Conversation
		signals TurnSignals
		kind    TurnKind
		outcome TurnOutcome
		status  string
	}{
		{name: "idle", conv: busy(&agent.Message{Role: agent.RoleAssistant, Done: true}), kind: TurnIdle, outcome: TurnOutcomeSucceeded},
		{name: "working", conv: busy(&agent.Message{Role: agent.RoleAssistant}), kind: TurnWorking, outcome: TurnOutcomeUnknown, status: text.Working()},
		{name: "thinking", conv: busy(&agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartReasoning, Status: agent.PartStreaming}}}), kind: TurnThinking, outcome: TurnOutcomeUnknown, status: text.Thinking()},
		{name: "retrying", conv: busy(&agent.Message{Role: agent.RoleAssistant, Meta: &agent.MessageMeta{Retry: &agent.MessageRetry{Attempt: 2}}}), kind: TurnRetrying, outcome: TurnOutcomeUnknown, status: text.Working()},
		{name: "compacting", conv: &agent.Conversation{Compacting: true, Messages: []*agent.Message{{Role: agent.RoleAssistant}}}, kind: TurnCompacting, outcome: TurnOutcomeUnknown},
		{name: "approval", conv: busy(&agent.Message{Role: agent.RoleAssistant}), signals: TurnSignals{WaitingApproval: true}, kind: TurnWaitingApproval, outcome: TurnOutcomeUnknown, status: text.WaitingApproval()},
		{name: "answer", conv: busy(&agent.Message{Role: agent.RoleAssistant}), signals: TurnSignals{WaitingAnswer: true}, kind: TurnWaitingAnswer, outcome: TurnOutcomeUnknown, status: text.WaitingAnswer()},
		{name: "waiting shell", conv: busy(&agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartTool, Tool: "shell", Status: agent.PartRunning}}}), kind: TurnWaitingShell, outcome: TurnOutcomeUnknown, status: text.WaitingShell()},
		{name: "waiting background", conv: busy(&agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartTool, Tool: "wait", Status: agent.PartRunning}}}), kind: TurnWaitingBackground, outcome: TurnOutcomeUnknown, status: text.WaitingBackground()},
		{name: "waiting subagent", conv: busy(&agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartTool, Tool: "subagent", Status: agent.PartRunning}}}), kind: TurnWaitingSubagents, outcome: TurnOutcomeUnknown, status: text.WaitingSubagent()},
		{name: "background subagent holds nothing", conv: busy(&agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{{Type: agent.PartTool, Tool: "subagent", Status: agent.PartRunning, Input: `{"background":true}`}}}), kind: TurnWorking, outcome: TurnOutcomeUnknown, status: text.Working()},
		{name: "failed", conv: busy(&agent.Message{Role: agent.RoleAssistant, Done: true, Err: "bad"}), kind: TurnFailed, outcome: TurnOutcomeFailed},
		{name: "failed before busy clears", conv: &agent.Conversation{Compacting: true, Messages: []*agent.Message{{Role: agent.RoleAssistant, Done: true, Err: "bad"}}}, kind: TurnFailed, outcome: TurnOutcomeFailed},
		{name: "interrupted", conv: busy(&agent.Message{Role: agent.RoleAssistant, Done: true, Meta: &agent.MessageMeta{Error: &agent.MessageError{Kind: agent.ErrorCanceled}}}), kind: TurnInterrupted, outcome: TurnOutcomeInterrupted},
		{name: "notice keeps interruption", conv: &agent.Conversation{Messages: []*agent.Message{{Role: agent.RoleAssistant, Done: true, Meta: &agent.MessageMeta{Error: &agent.MessageError{Kind: agent.ErrorCanceled}}}, {Role: agent.RoleNotice, Text: "background", Done: true}}}, kind: TurnInterrupted, outcome: TurnOutcomeInterrupted},
		{name: "notice keeps failure", conv: &agent.Conversation{Messages: []*agent.Message{{Role: agent.RoleAssistant, Done: true, Err: "bad"}, {Role: agent.RoleNotice, Text: "background", Done: true}}}, kind: TurnFailed, outcome: TurnOutcomeFailed},
		{name: "new user clears old interruption", conv: &agent.Conversation{Messages: []*agent.Message{{Role: agent.RoleAssistant, Done: true, Meta: &agent.MessageMeta{Error: &agent.MessageError{Kind: agent.ErrorCanceled}}}, {Role: agent.RoleUser, Text: "next", Done: true}}}, kind: TurnIdle, outcome: TurnOutcomeSucceeded},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := DeriveTurnView(tc.conv, tc.signals)
			if got.Kind != tc.kind || got.Outcome != tc.outcome {
				t.Fatalf("view %+v, want kind %v outcome %v", got, tc.kind, tc.outcome)
			}
			if status := got.Status(text); status != tc.status {
				t.Errorf("status %q, want %q", status, tc.status)
			}
		})
	}
}

// Stopping reads as interrupted before the run finishes, and a live thought brings its heading.
func TestTurnViewStoppingAndHeading(t *testing.T) {
	reply := &agent.Message{Role: agent.RoleAssistant, Parts: []agent.Part{{
		Type: agent.PartReasoning, Text: "checking\n## Reading the config\nmore", Status: agent.PartStreaming,
	}}}
	conv := &agent.Conversation{Messages: []*agent.Message{reply}}
	if got := DeriveTurnView(conv, TurnSignals{Stopping: true}); got.Kind != TurnInterrupted || !got.Stopping || got.Status(locales.In("en")) != "" {
		t.Errorf("stopping view %+v", got)
	}
	got := DeriveTurnView(conv, TurnSignals{})
	if got.Kind != TurnThinking || got.Heading != "Reading the config" {
		t.Errorf("thinking view %+v", got)
	}
}

// A retry keeps Working and says which attempt and countdown waits beside it.
func TestRetryNote(t *testing.T) {
	text := locales.In("en")
	view := TurnView{Kind: TurnRetrying, RetryAttempt: 2, RetryMessage: "  quota\nexceeded "}
	if got := view.RetryNote(text, 5); got != text.RetryAttemptWaiting(2, 5)+" · quota exceeded" {
		t.Errorf("countdown note %q", got)
	}
	if got := view.RetryNote(text, 0); got != text.RetryAttemptNow(2)+" · quota exceeded" {
		t.Errorf("retrying note %q", got)
	}
	if got := (TurnView{Kind: TurnWorking}).RetryNote(text, 5); got != "" {
		t.Errorf("working note %q", got)
	}
}
