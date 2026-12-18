package viewmodel

import (
	"encoding/json"
	"slices"
	"strings"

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
	TurnWaitingShell
	TurnWaitingBackground
	TurnWaitingSubagents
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
	Stopping        bool
}

// TurnView is the timeline's read model of a conversation's active or last turn.
type TurnView struct {
	Kind          TurnKind
	Outcome       TurnOutcome
	Live          bool
	Stopping      bool
	Heading       string
	RetryAttempt  int
	RetryMessage  string
	RetryAt       int64
	SubagentCount int
}

// DeriveTurnView projects conversation and app state into the phase the timeline shows.
func DeriveTurnView(conv *agent.Conversation, signals TurnSignals) TurnView {
	if conv == nil {
		return TurnView{Kind: TurnIdle, Outcome: TurnOutcomeUnknown}
	}
	if signals.Stopping || conv.Stopping() {
		return TurnView{Kind: TurnInterrupted, Outcome: TurnOutcomeInterrupted, Stopping: true}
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
	if last != nil && last.Meta != nil && last.Meta.Retry != nil {
		view.RetryAttempt = last.Meta.Retry.Attempt
		view.RetryMessage = last.Meta.Retry.Message
		view.RetryAt = last.Meta.Retry.At
	}
	switch {
	case signals.WaitingApproval:
		view.Kind = TurnWaitingApproval
	case signals.WaitingAnswer:
		view.Kind = TurnWaitingAnswer
	case last != nil && last.Meta != nil && last.Meta.Retry != nil:
		view.Kind = TurnRetrying
	case conv.Compacting:
		view.Kind = TurnCompacting
	case thinking(last):
		view.Kind = TurnThinking
		view.Heading = thinkingHeading(last)
	default:
		view.Kind, view.SubagentCount = waitingFor(last)
	}
	return view
}

// thinkingHeading returns the latest heading a live thought wrote.
func thinkingHeading(message *agent.Message) string {
	if message == nil {
		return ""
	}
	for i := len(message.Parts) - 1; i >= 0; i-- {
		part := &message.Parts[i]
		if part.Type != agent.PartReasoning || !reasoningVisible(*part) {
			continue
		}
		if heading := reasoningHeading(part.Text); heading != "" {
			return heading
		}
	}
	return ""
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
		if part.Type == agent.PartReasoning && reasoningVisible(*part) &&
			(part.Status == agent.PartStreaming || part.Status == agent.PartRunning) {
			return true
		}
	}
	return false
}

// toolActive reports whether a tool call is still streaming or running.
func toolActive(status string) bool {
	return status == agent.PartStreaming || status == agent.PartRunning
}

// toolBackground reports whether a call's input asks it to run in the background.
func toolBackground(input string) bool {
	var args struct {
		Background bool `json:"background"`
	}
	if input == "" || json.Unmarshal([]byte(input), &args) != nil {
		return false
	}
	return args.Background
}

// waitingFor says what a running step's tool calls hold the turn on.
func waitingFor(message *agent.Message) (TurnKind, int) {
	if message == nil {
		return TurnWorking, 0
	}
	shell, subagents := false, 0
	for i := range message.Parts {
		part := &message.Parts[i]
		if part.Type != agent.PartTool || !toolActive(part.Status) {
			continue
		}
		if part.Tool == "shell" {
			shell = true
		}
		if part.Tool == "subagent" && !toolBackground(part.Input) {
			subagents++
		}
	}
	if shell {
		return TurnWaitingShell, 0
	}
	for i := range slices.Backward(message.Parts) {
		part := &message.Parts[i]
		if part.Type != agent.PartTool || !toolActive(part.Status) {
			continue
		}
		switch part.Tool {
		case "wait":
			return TurnWaitingBackground, 0
		case "subagent":
			if !toolBackground(part.Input) {
				return TurnWaitingSubagents, max(subagents, 1)
			}
		}
		return TurnWorking, 0
	}
	return TurnWorking, 0
}

// Status returns the lane text for a live turn.
func (v TurnView) Status(text locales.Messages) string {
	switch v.Kind {
	case TurnWorking, TurnRetrying:
		return text.Working()
	case TurnThinking:
		return text.Thinking()
	case TurnWaitingApproval:
		return text.WaitingApproval()
	case TurnWaitingAnswer:
		return text.WaitingAnswer()
	case TurnWaitingShell:
		return text.WaitingShell()
	case TurnWaitingBackground:
		return text.WaitingBackground()
	case TurnWaitingSubagents:
		if v.SubagentCount <= 1 {
			return text.WaitingSubagent()
		}
		return text.WaitingSubagents()
	default:
		return ""
	}
}

// RetryNote returns the faint retry line beside Working, with secs left until the next attempt when known.
func (v TurnView) RetryNote(text locales.Messages, secs int) string {
	if v.Kind != TurnRetrying || v.RetryAttempt <= 0 {
		return ""
	}
	info := text.RetryAttemptNow(v.RetryAttempt)
	if secs > 0 {
		info = text.RetryAttemptWaiting(v.RetryAttempt, secs)
	}
	message := strings.Join(strings.Fields(v.RetryMessage), " ")
	if message == "" {
		return info
	}
	return info + " · " + message
}
