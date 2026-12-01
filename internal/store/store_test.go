package store

import (
	"encoding/json"
	"slices"
	"testing"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/permission"
	"lingzhu/internal/provider"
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
		Path:    "shell.log",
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
		part.Output != "ready" || part.OutputPath != "shell.log" || part.Status != agent.PartError {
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
