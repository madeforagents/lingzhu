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
		{name: "retrying", conv: busy(&agent.Message{Role: agent.RoleAssistant, Meta: &agent.MessageMeta{Retry: &agent.MessageRetry{Attempt: 2}}}), kind: TurnRetrying, outcome: TurnOutcomeUnknown, status: text.Retrying(2)},
		{name: "compacting", conv: &agent.Conversation{Compacting: true, Messages: []*agent.Message{{Role: agent.RoleAssistant}}}, kind: TurnCompacting, outcome: TurnOutcomeUnknown, status: text.Compacting()},
		{name: "approval", conv: busy(&agent.Message{Role: agent.RoleAssistant}), signals: TurnSignals{WaitingApproval: true}, kind: TurnWaitingApproval, outcome: TurnOutcomeUnknown, status: text.PermissionTitle()},
		{name: "answer", conv: busy(&agent.Message{Role: agent.RoleAssistant}), signals: TurnSignals{WaitingAnswer: true}, kind: TurnWaitingAnswer, outcome: TurnOutcomeUnknown, status: text.QuestionTitle()},
		{name: "failed", conv: busy(&agent.Message{Role: agent.RoleAssistant, Done: true, Err: "bad"}), kind: TurnFailed, outcome: TurnOutcomeFailed},
		{name: "failed before busy clears", conv: &agent.Conversation{Compacting: true, Messages: []*agent.Message{{Role: agent.RoleAssistant, Done: true, Err: "bad"}}}, kind: TurnFailed, outcome: TurnOutcomeFailed},
		{name: "interrupted", conv: busy(&agent.Message{Role: agent.RoleAssistant, Done: true, Meta: &agent.MessageMeta{Error: &agent.MessageError{Kind: agent.ErrorCanceled}}}), kind: TurnInterrupted, outcome: TurnOutcomeInterrupted, status: text.ToolCanceled()},
		{name: "notice keeps interruption", conv: &agent.Conversation{Messages: []*agent.Message{{Role: agent.RoleAssistant, Done: true, Meta: &agent.MessageMeta{Error: &agent.MessageError{Kind: agent.ErrorCanceled}}}, {Role: agent.RoleNotice, Text: "background", Done: true}}}, kind: TurnInterrupted, outcome: TurnOutcomeInterrupted, status: text.ToolCanceled()},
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
