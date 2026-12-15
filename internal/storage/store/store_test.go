package store

import (
	"encoding/base64"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/workspace/job"
)

// A conversation and its messages come back from a reopened database.
func TestChatsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation(7)
	conv.Title = "标题"
	conv.Draft = "草稿"
	conv.UpdatedAt = time.Unix(0, 1700000000123456789)
	conv.InstructionDigests = map[string]string{"AGENTS.md": "abc"}
	conv.InstructionsBase = "base instructions"
	conv.InstructionsText = "updated instructions"
	conv.SkillsBase = "- base"
	conv.SkillsText = "- base\n- new"
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "你好", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "你好！", Done: true},
		{ID: 3, Role: agent.RoleNotice, Text: "instructions changed", Done: true},
	}
	if err := s.SaveChats(Chats{Selected: 7, Conversations: []*agent.Conversation{conv}}); err != nil {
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
	if got.Selected != 7 || len(got.Conversations) != 1 {
		t.Fatalf("state %+v", got)
	}
	back := got.Conversations[0]
	if back.ID != 7 || back.Title != "标题" || back.Draft != "草稿" || len(back.Messages) != 3 {
		t.Errorf("conversation %+v", back)
	}
	if back.Messages[1].Text != "你好！" || !back.Messages[1].Done {
		t.Errorf("message %+v", back.Messages[1])
	}
	if back.Messages[2].Role != agent.RoleNotice || back.Messages[2].Text != "instructions changed" {
		t.Errorf("notice %+v", back.Messages[2])
	}
	if back.InstructionDigests["AGENTS.md"] != "abc" {
		t.Errorf("instruction digests %v", back.InstructionDigests)
	}
	if back.InstructionsBase != conv.InstructionsBase || back.InstructionsText != conv.InstructionsText ||
		back.SkillsBase != conv.SkillsBase || back.SkillsText != conv.SkillsText {
		t.Errorf("prompt baselines %+v", back)
	}
	if !back.UpdatedAt.Equal(conv.UpdatedAt) {
		t.Errorf("updated at %v, saved %v", back.UpdatedAt, conv.UpdatedAt)
	}
}

// A draft's text and settings come back from a reopened database.
func TestDraftRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	draft := agent.NewConversation(3)
	draft.Temporary = true
	draft.Draft = "还没发送的文字"
	draft.Workspace = `C:\work`
	draft.ModelProvider = "openai"
	draft.ModelID = "gpt"
	if err := s.SaveChats(Chats{Selected: 3, Conversations: []*agent.Conversation{draft}}); err != nil {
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
	if got.Selected != 3 || len(got.Conversations) != 1 {
		t.Fatalf("state %+v", got)
	}
	back := got.Conversations[0]
	if !back.Temporary || back.Draft != "还没发送的文字" || back.Workspace != `C:\work` ||
		back.ModelProvider != "openai" || back.ModelID != "gpt" {
		t.Errorf("draft %+v", back)
	}
}

// Queued prompts and a compaction summary come back from a reopened database.
func TestQueueAndSummaryRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation(8)
	conv.Queued = []string{"接着改测试", "再看一眼 README"}
	conv.Summary = "Earlier: fixed the store schema."
	conv.SummaryCutoff = 12
	conv.Messages = []*agent.Message{
		{ID: 12, Role: agent.RoleUser, Text: "old", Done: true},
		{ID: 13, Role: agent.RoleUser, Text: "new", Done: true},
	}
	if err := s.SaveChats(Chats{Selected: 8, Conversations: []*agent.Conversation{conv}}); err != nil {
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
	back := got.Conversations[0]
	if len(back.Queued) != 2 || back.Queued[0] != conv.Queued[0] || back.Queued[1] != conv.Queued[1] {
		t.Errorf("queued %+v", back.Queued)
	}
	if back.Summary != conv.Summary || back.SummaryCutoff != conv.SummaryCutoff {
		t.Errorf("summary %q cutoff %d", back.Summary, back.SummaryCutoff)
	}
}

// Typing into a conversation keeps its text, and the first save inserts the draft row.
func TestSaveDraftText(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	draft := agent.NewConversation(4)
	draft.Temporary = true
	draft.Workspace = `C:\work`
	draft.Draft = "第"
	if err := s.SaveDraftText(draft, 0); err != nil {
		t.Fatal(err)
	}
	draft.Draft = "第一行"
	if err := s.SaveDraftText(draft, 0); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Conversations) != 1 || !got.Conversations[0].Temporary ||
		got.Conversations[0].Draft != "第一行" || got.Conversations[0].Workspace != `C:\work` {
		t.Errorf("drafts %+v", got.Conversations)
	}
}

// The last model comes back from a reopened database.
func TestLastModelRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := provider.Ref{Provider: "custom-1", Model: "qwen"}
	if err := s.SaveLastModel(want); err != nil {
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
	got, err := s.LoadLastModel()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("last model %+v, want %+v", got, want)
	}
}

// Recent workspaces come back in order from a reopened database.
func TestRecentWorkspacesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`C:\work\second`, `C:\work\first`}
	if err := s.SaveRecentWorkspaces(want); err != nil {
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
	got, err := s.LoadRecentWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("recent workspaces %+v, want %+v", got, want)
	}
}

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

// Conversations keep their sidebar order and the chosen one.
func TestChatOrder(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	first := agent.NewConversation(1)
	first.Title = "第一个"
	second := agent.NewConversation(2)
	second.Title = "第二个"
	if err := s.SaveChats(Chats{Selected: 2, Conversations: []*agent.Conversation{first, second}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if got.Selected != 2 || len(got.Conversations) != 2 {
		t.Fatalf("state %+v", got)
	}
	if got.Conversations[0].ID != 1 || got.Conversations[1].ID != 2 {
		t.Errorf("order %d, %d", got.Conversations[0].ID, got.Conversations[1].ID)
	}
}

// Providers come back from a reopened database.
func TestProviderRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := provider.Config{
		ID:          "custom-a1b2",
		Preset:      provider.Custom,
		Name:        "Local",
		BaseURL:     "http://127.0.0.1:11434/v1",
		ChatPath:    "/chat/completions",
		ModelsPath:  "/models",
		KeyRequired: false,
		Models: []provider.Model{{
			ID:               "qwen",
			Name:             "Qwen",
			ContextWindow:    32768,
			MaxOutput:        4096,
			Tools:            true,
			ReasoningEfforts: []string{"low", "high", "max"},
			Disabled:         true,
		}},
	}
	if err := s.SaveProvider(want); err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation(1)
	conv.ModelProvider = want.ID
	conv.ModelID = "qwen"
	conv.ReasoningEffort = "high"
	conv.Workspace = `C:\work`
	conv.Closed = true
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
	providers, err := s.LoadProviders()
	if err != nil {
		t.Fatal(err)
	}
	if len(providers) != 1 {
		t.Fatalf("%d providers", len(providers))
	}
	got := providers[0]
	if got.ID != want.ID || got.Preset != want.Preset || got.BaseURL != want.BaseURL ||
		len(got.Models) != 1 || got.Models[0].ID != "qwen" || !got.Models[0].Disabled ||
		len(got.Models[0].ReasoningEfforts) != 3 || got.Models[0].ReasoningEfforts[2] != "max" {
		t.Errorf("provider %+v", got)
	}
	chats, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	back := chats.Conversations[0]
	if back.ModelProvider != want.ID || back.ModelID != "qwen" || back.ReasoningEffort != "high" ||
		back.Workspace != `C:\work` || back.SessionID == "" || !back.Closed {
		t.Errorf("conversation %+v", back)
	}
}

// A reply that streamed when the app quit comes back whole, and an empty one goes.
func TestChatsNormalize(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	conv := agent.NewConversation(1)
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "问题", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "部分回答", Done: false},
		{ID: 3, Role: agent.RoleAssistant, Text: "", Done: false},
	}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	msgs := got.Conversations[0].Messages
	if len(msgs) != 2 {
		t.Fatalf("%d messages after loading", len(msgs))
	}
	if !msgs[1].Done || msgs[1].Text != "部分回答" {
		t.Errorf("reply %+v", msgs[1])
	}
}

// An empty directory has no data directory to open.
func TestOpenWithoutDir(t *testing.T) {
	if _, err := Open(""); err == nil {
		t.Error("no error for an empty directory")
	}
}

// The catalog body and its last check survive a reopened database.
func TestCatalogCacheRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	cache := CatalogCache{
		UpdatedAt: 1700000000000,
		Digest:    "digest",
		Body:      `{"p":{"models":{"m":{"reasoning":true}}}}`,
	}
	meta := CatalogMeta{UpdatedAt: 1700000001000, Digest: "digest", ETag: `"v1"`}
	if err := s.SaveCatalogCache(cache); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCatalogMeta(meta); err != nil {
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
	gotCache, gotMeta, found, err := s.LoadCatalogCache()
	if err != nil || !found {
		t.Fatalf("cache %+v %+v %v %v", gotCache, gotMeta, found, err)
	}
	if gotCache != cache || gotMeta != meta {
		t.Errorf("cache %+v meta %+v", gotCache, gotMeta)
	}
}

// A corrupt cached body is dropped instead of blocking the next fetch.
func TestCatalogCacheDropsCorruptBody(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES (?, ?)",
		catalogCacheKey, `{"updatedAt":1,"body":`,
	); err != nil {
		t.Fatal(err)
	}
	if _, _, found, err := s.LoadCatalogCache(); err != nil || found {
		t.Fatalf("found %v, err %v", found, err)
	}
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM app_state WHERE key = ?", catalogCacheKey).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("corrupt cache left %d rows", count)
	}
}

// A save updates what changed, removes what is gone, and keeps the rows that are still there, so a long conversation is not rewritten each time.
func TestSaveChatsIncremental(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	conv := agent.NewConversation(1)
	conv.Title = "kept"
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "hi", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "old", Done: true},
	}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}

	conv.Messages = conv.Messages[:1]
	conv.Messages = append(conv.Messages, &agent.Message{ID: 3, Role: agent.RoleAssistant, Text: "new", Done: true})
	conv.Title = "changed"
	second := agent.NewConversation(2)
	second.Title = "second"
	if err := s.SaveChats(Chats{Selected: 2, Conversations: []*agent.Conversation{conv, second}}); err != nil {
		t.Fatal(err)
	}

	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if got.Selected != 2 || len(got.Conversations) != 2 {
		t.Fatalf("state %+v", got)
	}
	if got.Conversations[0].Title != "changed" {
		t.Errorf("title %q", got.Conversations[0].Title)
	}
	msgs := got.Conversations[0].Messages
	if len(msgs) != 2 || msgs[1].ID != 3 || msgs[1].Text != "new" {
		t.Errorf("messages %+v", msgs)
	}

	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	got, err = s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Conversations) != 1 || got.Conversations[0].ID != 1 {
		t.Errorf("conversations after removing one: %+v", got.Conversations)
	}
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM messages WHERE conversation_id = 2").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("%d messages left for the removed conversation", count)
	}
}

// A message that changes in place keeps its conversation and is updated.
func TestSaveChatsUpdatesMessage(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	conv := agent.NewConversation(1)
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant, Text: "partial"}}
	if err := s.SaveChats(Chats{Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	conv.Messages[0].Text = "whole"
	conv.Messages[0].Done = true
	if err := s.SaveChats(Chats{Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}

	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Conversations) != 1 || len(got.Conversations[0].Messages) != 1 {
		t.Fatalf("state %+v", got)
	}
	message := got.Conversations[0].Messages[0]
	if message.Text != "whole" || !message.Done {
		t.Errorf("message %+v", message)
	}
}

// Background commands survive a database round trip and keep their final state.
func TestJobRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	record := job.Record{
		ID:             "job_1",
		ConversationID: 7,
		Command:        "go test ./...",
		Workdir:        "C:/work",
		OutputID:       "out_1",
		PID:            123,
		Status:         job.Running,
		StartedAt:      10,
	}
	if err := s.SaveJob(record); err != nil {
		t.Fatal(err)
	}
	records, err := s.LoadJobs()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Command != record.Command || records[0].Status != job.Running {
		t.Fatalf("loaded %+v", records)
	}
	record.Status = job.Done
	record.ExitCode = 0
	record.CompletedAt = 20
	record.Notified = true
	if err := s.FinishJob(record); err != nil {
		t.Fatal(err)
	}
	records, err = s.LoadJobs()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Status != job.Done || !records[0].Notified || records[0].CompletedAt != 20 {
		t.Errorf("finished %+v", records)
	}
}

// A kept output is read back by its id, and a cleanup drops only the old ones.
func TestOutputRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	id, err := s.SaveOutput("full output")
	if err != nil {
		t.Fatal(err)
	}
	text, ok, err := s.LoadOutput(id)
	if err != nil || !ok || text != "full output" {
		t.Fatalf("output %q %v %v", text, ok, err)
	}
	if _, ok, err := s.LoadOutput("missing"); err != nil || ok {
		t.Errorf("missing output %v %v", ok, err)
	}
	if err := s.CleanupOutputs(time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := s.LoadOutput(id); err != nil || ok {
		t.Errorf("output outlived its cleanup: %v %v", ok, err)
	}
}

// A state value survives a database round trip.
func TestStateRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, ok, err := s.LoadState("windowStates"); err != nil || ok {
		t.Fatalf("state before saving: %v %v", ok, err)
	}
	if err := s.SaveState("windowStates", `{"main":{}}`); err != nil {
		t.Fatal(err)
	}
	value, ok, err := s.LoadState("windowStates")
	if err != nil || !ok || value != `{"main":{}}` {
		t.Fatalf("state %q %v %v", value, ok, err)
	}
	if err := s.SaveState("windowStates", `{"main":{"x":1}}`); err != nil {
		t.Fatal(err)
	}
	if value, _, _ := s.LoadState("windowStates"); value != `{"main":{"x":1}}` {
		t.Errorf("state was not replaced: %q", value)
	}
}

// Metadata saves keep existing messages and remove conversations the new state no longer holds.
func TestSaveChatsMeta(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	conv := agent.NewConversation(1)
	conv.Title = "old"
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Text: "hello", Done: true}}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	conv.Title = "new"
	conv.Closed = true
	if err := s.SaveChatsMeta(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Conversations) != 1 || got.Conversations[0].Title != "new" || !got.Conversations[0].Closed {
		t.Fatalf("meta after save %+v", got.Conversations)
	}
	if len(got.Conversations[0].Messages) != 1 || got.Conversations[0].Messages[0].Text != "hello" {
		t.Errorf("messages after meta save %+v", got.Conversations[0].Messages)
	}
	other := agent.NewConversation(2)
	if err := s.SaveChatsMeta(Chats{Selected: 2, Conversations: []*agent.Conversation{other}}); err != nil {
		t.Fatal(err)
	}
	got, err = s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Conversations) != 1 || got.Conversations[0].ID != 2 || got.Selected != 2 {
		t.Errorf("conversations after removal %+v selected %d", got.Conversations, got.Selected)
	}
}

// Queued prompts can be saved without replacing the conversation's messages.
func TestSaveQueued(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	conv := agent.NewConversation(1)
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Text: "kept", Done: true}}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveQueued(1, []string{"next"}); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	loaded := got.Conversations[0]
	if len(loaded.Queued) != 1 || loaded.Queued[0] != "next" || len(loaded.Messages) != 1 || loaded.Messages[0].Text != "kept" {
		t.Errorf("conversation %+v", loaded)
	}
}

// Inline images persist as deduplicated blobs and load back as data URIs.
func TestImagesStoredAsBlobs(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	uri := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("image-bytes"))
	extra := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString([]byte("other-bytes"))
	conv := agent.NewConversation(1)
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "look", Done: true, Parts: []agent.Part{
			{Type: agent.PartText, Text: "look", Status: agent.PartDone},
			{Type: agent.PartImage, Text: "image/png", Input: "x.png", Image: uri},
		}},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartTool, Tool: "read", ToolCallID: "c1", Status: agent.PartDone, Image: uri, Images: []string{uri, extra}},
		}},
	}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	var stored string
	if err := s.db.QueryRow("SELECT parts_json FROM messages WHERE conversation_id = 1 AND id = 2").Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(stored, "data:image") || !strings.Contains(stored, "blob:") {
		t.Errorf("stored parts_json %q", stored)
	}
	var blobs int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM blobs").Scan(&blobs); err != nil {
		t.Fatal(err)
	}
	if blobs != 2 {
		t.Errorf("blob rows %d, want 2", blobs)
	}
	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	loaded := got.Conversations[0].Messages
	if loaded[0].Parts[1].Image != uri || loaded[1].Parts[0].Image != uri {
		t.Errorf("loaded images %+v %+v", loaded[0].Parts[1], loaded[1].Parts[0])
	}
	if len(loaded[1].Parts[0].Images) != 2 || loaded[1].Parts[0].Images[1] != extra {
		t.Errorf("loaded extra images %+v", loaded[1].Parts[0].Images)
	}
}

// Blob cleanup drops old images no message references and keeps the ones still in history.
func TestCleanupUnusedBlobs(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	kept := "data:image/png;base64," + base64.StdEncoding.EncodeToString([]byte("kept-image"))
	dropped := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString([]byte("dropped-image"))
	first := agent.NewConversation(1)
	first.Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Done: true, Parts: []agent.Part{
		{Type: agent.PartImage, Text: "image/png", Image: kept},
	}}}
	second := agent.NewConversation(2)
	second.Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Done: true, Parts: []agent.Part{
		{Type: agent.PartImage, Text: "image/jpeg", Image: dropped},
	}}}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{first, second}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{first}}); err != nil {
		t.Fatal(err)
	}
	if err := s.CleanupUnusedBlobs(time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM blobs").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Errorf("blob rows %d, want 1", count)
	}
	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if image := got.Conversations[0].Messages[0].Parts[0].Image; image != kept {
		t.Errorf("kept image %q", image)
	}
}

// Unused-output cleanup keeps outputs still referenced by messages or shell jobs.
func TestCleanupUnusedOutputs(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	messageOutput, err := s.SaveOutput("message output")
	if err != nil {
		t.Fatal(err)
	}
	jobOutput, err := s.SaveOutput("job output")
	if err != nil {
		t.Fatal(err)
	}
	orphan, err := s.SaveOutput("orphan output")
	if err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation(1)
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{Type: agent.PartTool, Status: agent.PartDone, Tool: "shell", OutputID: messageOutput}},
	}}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveJob(job.Record{ID: "j1", OutputID: jobOutput, Status: job.Running}); err != nil {
		t.Fatal(err)
	}
	if err := s.CleanupUnusedOutputs(time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	for name, id := range map[string]string{"message": messageOutput, "job": jobOutput} {
		if _, ok, err := s.LoadOutput(id); err != nil || !ok {
			t.Errorf("%s output was deleted: %v %v", name, ok, err)
		}
	}
	if _, ok, err := s.LoadOutput(orphan); err != nil || ok {
		t.Errorf("orphan output survived: %v %v", ok, err)
	}
}

// Desktop notifications are on until the user turns them off, and the choice survives a reopen.
func TestNotificationsSetting(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	on, err := s.LoadNotifications()
	if err != nil || !on {
		t.Fatalf("default %v, %v", on, err)
	}
	if err := s.SaveNotifications(false); err != nil {
		t.Fatal(err)
	}
	on, err = s.LoadNotifications()
	if err != nil || on {
		t.Errorf("after saving off %v, %v", on, err)
	}
}

// Replacing and deleting messages drops rows the conversation no longer holds.
func TestReplaceAndDeleteMessages(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	conv := agent.NewConversation(1)
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "one", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "two", Done: true},
		{ID: 3, Role: agent.RoleUser, Text: "three", Done: true},
	}
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	if err := s.ReplaceMessages(1, []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "one", Done: true},
		{ID: 3, Role: agent.RoleUser, Text: "changed", Done: true},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Conversations[0].Messages) != 2 || got.Conversations[0].Messages[1].Text != "changed" {
		t.Fatalf("messages after replace %+v", got.Conversations[0].Messages)
	}
	if err := s.DeleteMessagesFrom(1, 3); err != nil {
		t.Fatal(err)
	}
	got, err = s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Conversations[0].Messages) != 1 || got.Conversations[0].Messages[0].ID != 1 {
		t.Errorf("messages after delete %+v", got.Conversations[0].Messages)
	}
}
