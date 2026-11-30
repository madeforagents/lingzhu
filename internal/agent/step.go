package agent

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// Step kinds.
const (
	StepChat       = "chat"
	StepCompaction = "compaction"
)

// Step statuses.
const (
	StepRunning  = "running"
	StepDone     = "done"
	StepError    = "error"
	StepCanceled = "canceled"
)

// Step is one model call: what asked, what the service reported, and how long
// it took. Times are Unix milliseconds.
type Step struct {
	ID              string
	MessageID       uint64
	Kind            string
	Provider        string
	Model           string
	ReasoningEffort string
	ResponseID      string
	ResponseModel   string
	Status          string
	StartedAt       int64
	FirstTokenAt    int64
	CompletedAt     int64
	Finish          string
	RawFinish       string
	Tokens          *TokenUsage
	Cost            float64
	Error           *MessageError
}

// NewStep starts recording one model call.
func NewStep(kind string, messageID uint64, request MessageRequest) *Step {
	return &Step{
		ID:              newStepID(),
		MessageID:       messageID,
		Kind:            kind,
		Provider:        request.Provider,
		Model:           request.Model,
		ReasoningEffort: request.ReasoningEffort,
		Status:          StepRunning,
		StartedAt:       time.Now().UnixMilli(),
	}
}

// Snapshot returns a copy safe to hand to a writer while the call continues.
func (s *Step) Snapshot() *Step {
	if s == nil {
		return nil
	}
	copied := *s
	if s.Tokens != nil {
		tokens := *s.Tokens
		copied.Tokens = &tokens
	}
	if s.Error != nil {
		failure := *s.Error
		copied.Error = &failure
	}
	return &copied
}

// MergeResponse records what the service said about the call.
func (s *Step) MergeResponse(response *ResponseMeta) {
	if s == nil || response == nil {
		return
	}
	if response.ID != "" {
		s.ResponseID = response.ID
	}
	if response.Model != "" {
		s.ResponseModel = response.Model
	}
	if response.Finish != "" {
		s.Finish = response.Finish
	}
	if response.RawFinish != "" {
		s.RawFinish = response.RawFinish
	}
	if response.Tokens != nil {
		s.Tokens = mergeTokens(s.Tokens, response.Tokens)
	}
}

// NoteFirstToken records when the provider first sent content.
func (s *Step) NoteFirstToken() {
	if s != nil && s.FirstTokenAt == 0 {
		s.FirstTokenAt = time.Now().UnixMilli()
	}
}

// Complete marks a call that ended without an error.
func (s *Step) Complete() {
	if s == nil || s.CompletedAt != 0 {
		return
	}
	s.Status = StepDone
	s.CompletedAt = time.Now().UnixMilli()
}

// Fail marks a call that ended in an error.
func (s *Step) Fail(err error) {
	if s == nil || s.CompletedAt != 0 {
		return
	}
	s.Status = StepError
	s.Error = messageErrorOf(err)
	s.CompletedAt = time.Now().UnixMilli()
}

// Cancel marks a call the user stopped.
func (s *Step) Cancel(err error) {
	if s == nil || s.CompletedAt != 0 {
		return
	}
	s.Status = StepCanceled
	s.Error = &MessageError{Kind: ErrorCanceled, Message: err.Error()}
	s.CompletedAt = time.Now().UnixMilli()
}

// newStepID makes an opaque id for one model call.
func newStepID() string {
	var b [12]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "step_" + time.Now().Format("20060102150405.000000000")
	}
	return "step_" + hex.EncodeToString(b[:])
}
