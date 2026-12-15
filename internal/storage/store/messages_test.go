package store

import (
	"encoding/json"
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

// Tool parts, tool calls and remembered approvals survive a reopen.
func TestPartsAndPermissions(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation(1)
	conv.Messages = []*agent.Message{{
		ID:   1,
		Role: agent.RoleAssistant,
		Text: "checking",
		Done: true,
		Parts: []agent.Part{
			{Type: "text", Text: "checking", Status: agent.PartDone},
			{
				Type: "tool", Status: agent.PartDone, ToolCallID: "call_1", Tool: "read",
				Input: `{"path":"a.go"}`, Output: "package a", Diff: "--- a/a.go\n+++ b/a.go\n",
				StartedAt: 100, CompletedAt: 250,
			},
		},
		ToolCalls: []agent.ToolCall{{ID: "call_1", Name: "read", Arguments: `{"path":"a.go"}`}},
	}}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SavePermissionRule(permission.Rule{Action: "shell", Resource: "echo hi", Effect: permission.Allow}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	chats, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(chats.Conversations) != 1 || len(chats.Conversations[0].Messages) != 1 {
		t.Fatalf("chats %+v", chats)
	}
	message := chats.Conversations[0].Messages[0]
	if len(message.Parts) != 2 || message.Parts[1].Output != "package a" ||
		message.Parts[1].ToolCallID != "call_1" || len(message.ToolCalls) != 1 ||
		message.Parts[1].StartedAt != 100 || message.Parts[1].CompletedAt != 250 {
		t.Errorf("message %+v", message)
	}
	rules, err := s.LoadPermissionRules()
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 1 || rules[0].Action != "shell" || rules[0].Resource != "echo hi" {
		t.Errorf("rules %+v", rules)
	}
}

// A notice card comes back from a reopened database.
func TestNoticeCardRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation(1)
	conv.NoticeCard("stopped", &agent.NoticeCard{
		Kind:    agent.NoticeBackground,
		Title:   "stopped",
		Command: "npm run dev",
		Output:  "ready",
		ID:      "out_1",
		Outcome: agent.NoticeFailed,
	})
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	chats, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	part := chats.Conversations[0].Messages[0].NoticePart()
	if part == nil {
		t.Fatal("no notice card")
	}
	if got := chats.Conversations[0].Messages[0].Text; got != "stopped" {
		t.Errorf("text %q", got)
	}
	if part.Tool != agent.NoticeBackground || part.Text != "stopped" || part.Input != "npm run dev" ||
		part.Output != "ready" || part.OutputID != "out_1" || part.Status != agent.PartError {
		t.Errorf("part %+v", part)
	}
}

// A message's model call metadata comes back from a reopened database.
func TestMessageMetaRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation(1)
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "hi", Done: true},
		{
			ID: 2, Role: agent.RoleAssistant, Text: "answer", Done: true,
			Meta: &agent.MessageMeta{
				StepID:          "step_1",
				Provider:        "p",
				Model:           "requested",
				ReasoningEffort: "high",
				ResponseID:      "resp_1",
				ResponseModel:   "served",
				Finish:          "stop",
				RawFinish:       "stop",
				Tokens:          &agent.TokenUsage{Input: 10, Output: 2, Reasoning: 1, CacheRead: 3},
				Native:          json.RawMessage(`{"field":"reasoning_content","details":[{"type":"reasoning.text","text":"think","signature":"sig"}],"opaque":"opaque"}`),
				Error:           &agent.MessageError{Kind: "status", Status: "401", Body: "bad key", Message: "bad key"},
				Retry:           &agent.MessageRetry{Attempt: 2, Message: "retry"},
				CreatedAt:       100,
				FirstTokenAt:    120,
				CompletedAt:     200,
			},
		},
	}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Conversations) != 1 || len(got.Conversations[0].Messages) != 2 {
		t.Fatalf("chats %+v", got)
	}
	if got.Conversations[0].Messages[0].Meta != nil {
		t.Errorf("user meta %+v", got.Conversations[0].Messages[0].Meta)
	}
	meta := got.Conversations[0].Messages[1].Meta
	if meta == nil {
		t.Fatal("no assistant meta")
	}
	if meta.StepID != "step_1" || meta.Provider != "p" || meta.Model != "requested" || meta.ReasoningEffort != "high" ||
		meta.ResponseID != "resp_1" || meta.ResponseModel != "served" ||
		meta.Finish != "stop" || meta.RawFinish != "stop" {
		t.Errorf("meta %+v", meta)
	}
	if meta.Tokens == nil || *meta.Tokens != (agent.TokenUsage{Input: 10, Output: 2, Reasoning: 1, CacheRead: 3}) {
		t.Errorf("tokens %+v", meta.Tokens)
	}
	var native agent.ReasoningNative
	if err := json.Unmarshal(meta.Native, &native); err != nil || native.Field != "reasoning_content" ||
		native.Opaque != "opaque" || len(native.Details) == 0 {
		t.Errorf("native %q", meta.Native)
	}
	if meta.Error == nil || meta.Error.Kind != "status" || meta.Error.Status != "401" || meta.Error.Body != "bad key" {
		t.Errorf("error %+v", meta.Error)
	}
	if meta.Retry == nil || meta.Retry.Attempt != 2 || meta.Retry.Message != "retry" {
		t.Errorf("retry %+v", meta.Retry)
	}
	if meta.CreatedAt != 100 || meta.FirstTokenAt != 120 || meta.CompletedAt != 200 {
		t.Errorf("times %+v", meta)
	}
}

// Model calls keep their start and final state, including compaction calls.
func TestStepRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation(1)
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	chat := &agent.Step{
		ID: "step_1", MessageID: 2, Kind: agent.StepChat,
		Provider: "p", Model: "requested", ReasoningEffort: "high",
		Status: agent.StepRunning, StartedAt: 100,
	}
	if err := s.SaveStep(1, chat); err != nil {
		t.Fatal(err)
	}
	chat.ResponseID = "resp_1"
	chat.ResponseModel = "served"
	chat.Status = agent.StepDone
	chat.FirstTokenAt = 120
	chat.CompletedAt = 200
	chat.Finish = "stop"
	chat.RawFinish = "stop"
	chat.Tokens = &agent.TokenUsage{Input: 10, Output: 2, Reasoning: 1, CacheRead: 3}
	if err := s.SaveStep(1, chat); err != nil {
		t.Fatal(err)
	}
	failed := &agent.Step{
		ID: "step_2", Kind: agent.StepCompaction, Status: agent.StepError,
		StartedAt: 300, CompletedAt: 400,
		Error: &agent.MessageError{Kind: "server", Message: "busy"},
	}
	if err := s.SaveStep(1, failed); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	steps, err := s.LoadSteps(1)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 2 {
		t.Fatalf("steps %+v", steps)
	}
	got := steps[0]
	if got.ID != "step_1" || got.MessageID != 2 || got.Kind != agent.StepChat ||
		got.Provider != "p" || got.Model != "requested" || got.ReasoningEffort != "high" ||
		got.ResponseID != "resp_1" || got.ResponseModel != "served" ||
		got.Status != agent.StepDone || got.StartedAt != 100 || got.FirstTokenAt != 120 ||
		got.CompletedAt != 200 || got.Finish != "stop" || got.RawFinish != "stop" {
		t.Errorf("chat step %+v", got)
	}
	if got.Tokens == nil || *got.Tokens != (agent.TokenUsage{Input: 10, Output: 2, Reasoning: 1, CacheRead: 3}) {
		t.Errorf("chat tokens %+v", got.Tokens)
	}
	compaction := steps[1]
	if compaction.Kind != agent.StepCompaction || compaction.Status != agent.StepError ||
		compaction.Error == nil || compaction.Error.Kind != "server" || compaction.Error.Message != "busy" {
		t.Errorf("compaction step %+v", compaction)
	}
}

// A streaming message updates in place and leaves its neighbours alone.
func TestSaveMessageBoundary(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation(1)
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "hi", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "partial", Done: false, Parts: []agent.Part{
			{Type: agent.PartText, Text: "partial", Status: agent.PartStreaming},
		}},
	}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	done := &agent.Message{
		ID: 2, Role: agent.RoleAssistant, Text: "final", Done: true,
		Parts: []agent.Part{{Type: agent.PartText, Text: "final", Status: agent.PartDone}},
		Meta:  &agent.MessageMeta{Provider: "p", Model: "m", Finish: "stop", CompletedAt: 200},
	}
	if err := s.SaveMessage(1, 1, done); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Conversations) != 1 || len(got.Conversations[0].Messages) != 2 {
		t.Fatalf("chats %+v", got)
	}
	first, second := got.Conversations[0].Messages[0], got.Conversations[0].Messages[1]
	if first.Text != "hi" {
		t.Errorf("user message %+v", first)
	}
	if second.Text != "final" || !second.Done || len(second.Parts) != 1 || second.Parts[0].Status != agent.PartDone {
		t.Errorf("assistant message %+v", second)
	}
	if second.Meta == nil || second.Meta.Finish != "stop" || second.Meta.CompletedAt != 200 {
		t.Errorf("assistant meta %+v", second.Meta)
	}
}
