package app

import (
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/workspace/tool"
)

// Waiting dialogs select the phase only for the conversation that opened them.
func TestTurnViewWaitingDialogs(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant}}
	permission := &permissionPrompt{convID: conv.ID}
	a.permission.Enqueue(permission)
	if got := a.turnView(conv); got.Kind != viewmodel.TurnWaitingApproval {
		t.Fatalf("permission phase %+v", got)
	}
	a.permission.Take()
	question := newQuestionPrompt([]tool.QuestionPrompt{{Question: "Which?"}})
	question.convID = conv.ID
	a.question.Enqueue(question)
	if got := a.turnView(conv); got.Kind != viewmodel.TurnWaitingAnswer {
		t.Fatalf("question phase %+v", got)
	}
	a.question.Take()
	if got := a.turnView(conv); got.Kind != viewmodel.TurnWorking {
		t.Fatalf("settled dialog phase %+v", got)
	}
}
