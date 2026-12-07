package viewmodel

import (
	"slices"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/locales"
)

// TurnKind is the phase the active turn shows in the timeline.
type TurnKind uint8

const (
	TurnIdle TurnKind = iota
	TurnWorking
	TurnThinking
	TurnRetrying
	TurnCompacting
	TurnWaitingApproval
	TurnWaitingAnswer
	TurnFailed
	TurnInterrupted
)

// TurnOutcome is how the last settled turn ended.
type TurnOutcome uint8

const (
	TurnOutcomeUnknown TurnOutcome = iota
	TurnOutcomeSucceeded
	TurnOutcomeFailed
	TurnOutcomeInterrupted
)

// TurnSignals are waits owned by the app rather than the conversation.
type TurnSignals struct {
	WaitingApproval bool
	WaitingAnswer   bool
}

// TurnView is the timeline's read model of a conversation's active or last turn.
type TurnView struct {
	Kind    TurnKind
	Outcome TurnOutcome
	Live    bool
	Retry   *agent.MessageRetry
}

// DeriveTurnView projects conversation and app state into the phase the timeline shows.
func DeriveTurnView(conv *agent.Conversation, signals TurnSignals) TurnView {
	if conv == nil {
		return TurnView{Kind: TurnIdle, Outcome: TurnOutcomeUnknown}
	}
	last, lastIndex := lastAssistant(conv)
	newerUser := false
	for i := lastIndex + 1; i < len(conv.Messages); i++ {
		if conv.Messages[i].Role == agent.RoleUser {
			newerUser = true
			break
		}
	}
	if last != nil && last.Done && !newerUser {
		if last.Err != "" {
			return TurnView{Kind: TurnFailed, Outcome: TurnOutcomeFailed}
		}
		if last.Meta != nil && last.Meta.Error != nil && last.Meta.Error.Kind == agent.ErrorCanceled {
			return TurnView{Kind: TurnInterrupted, Outcome: TurnOutcomeInterrupted}
		}
	}
	if !conv.Busy() {
		return TurnView{Kind: TurnIdle, Outcome: TurnOutcomeSucceeded}
	}
	view := TurnView{Kind: TurnWorking, Outcome: TurnOutcomeUnknown, Live: true}
	switch {
	case signals.WaitingApproval:
		view.Kind = TurnWaitingApproval
	case signals.WaitingAnswer:
		view.Kind = TurnWaitingAnswer
	case last != nil && last.Meta != nil && last.Meta.Retry != nil:
		view.Kind = TurnRetrying
		view.Retry = last.Meta.Retry
	case conv.Compacting:
		view.Kind = TurnCompacting
	case thinking(last):
		view.Kind = TurnThinking
	}
	return view
}

// lastAssistant returns the newest assistant message and its index, if there is one.
func lastAssistant(conv *agent.Conversation) (*agent.Message, int) {
	for i, m := range slices.Backward(conv.Messages) {
		if m.Role == agent.RoleAssistant {
			return conv.Messages[i], i
		}
	}
	return nil, -1
}

// thinking reports whether the active assistant is still streaming visible reasoning.
func thinking(message *agent.Message) bool {
	if message == nil {
		return false
	}
	for i := range message.Parts {
		part := &message.Parts[i]
		if part.Type == agent.PartReasoning && ReasoningVisible(*part) &&
			(part.Status == agent.PartStreaming || part.Status == agent.PartRunning) {
			return true
		}
	}
	return false
}

// Status returns the lane text for a live or interrupted turn.
func (v TurnView) Status(text locales.Messages) string {
	switch v.Kind {
	case TurnWorking:
		return text.Working()
	case TurnThinking:
		return text.Thinking()
	case TurnRetrying:
		attempt := 0
		if v.Retry != nil {
			attempt = v.Retry.Attempt
		}
		return text.Retrying(attempt)
	case TurnCompacting:
		return text.Compacting()
	case TurnWaitingApproval:
		return text.PermissionTitle()
	case TurnWaitingAnswer:
		return text.QuestionTitle()
	case TurnInterrupted:
		return text.ToolCanceled()
	default:
		return ""
	}
}
