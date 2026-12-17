package store

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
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
	conv.ActiveTools = []string{"mcp__files__read"}
	conv.ToolDigests = map[string]string{"mcp__files__read": "def"}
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
	if len(back.ActiveTools) != 1 || back.ActiveTools[0] != "mcp__files__read" {
		t.Errorf("active tools %+v", back.ActiveTools)
	}
	if back.ToolDigests["mcp__files__read"] != "def" {
		t.Errorf("tool digests %+v", back.ToolDigests)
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
	conv.NativeWindow = []json.RawMessage{json.RawMessage(`{"type":"compaction","id":"cmp_1","encrypted_content":"sekrit"}`)}
	conv.NativeProvider = "openai"
	conv.NativeModel = "gpt-5-mini"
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
	if len(back.NativeWindow) != 1 || !strings.Contains(string(back.NativeWindow[0]), "sekrit") ||
		back.NativeProvider != "openai" || back.NativeModel != "gpt-5-mini" {
		t.Errorf("native window %s %q %q", back.NativeWindow, back.NativeProvider, back.NativeModel)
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
