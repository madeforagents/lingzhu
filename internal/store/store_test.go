package store

import (
	"database/sql"
	"os"
	"path/filepath"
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

// Queued prompts and a compaction summary come back from a reopened
// database.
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

// Typing into a conversation keeps its text, and the first save inserts the
// draft row.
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
		message.Parts[1].ToolCallID != "call_1" || len(message.ToolCalls) != 1 {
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

// A reply that streamed when the app quit comes back whole, and an empty
// one goes.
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

// The JSON files of earlier versions are imported when the database is
// empty.
func TestMigratesJSON(t *testing.T) {
	dir := t.TempDir()
	chats := `{
  "selected": 7,
  "conversations": [
    {"id": 7, "title": "旧会话", "messages": [
      {"id": 1, "role": 0, "text": "旧问题", "done": true}
    ]}
  ]
}`
	config := `{"base_url": "https://old.example.com/v1", "model": "old-model"}`
	if err := os.WriteFile(filepath.Join(dir, chatsFile), []byte(chats), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, settingsFile), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if got.Selected != 7 || len(got.Conversations) != 1 || got.Conversations[0].Title != "旧会话" {
		t.Fatalf("chats %+v", got)
	}
	if len(got.Conversations[0].Messages) != 1 || got.Conversations[0].Messages[0].Text != "旧问题" {
		t.Errorf("messages %+v", got.Conversations[0].Messages)
	}
	providers, err := s.LoadProviders()
	if err != nil {
		t.Fatal(err)
	}
	if len(providers) != 1 || providers[0].BaseURL != "https://old.example.com/v1" {
		t.Fatalf("providers %+v", providers)
	}
	if _, err := os.Stat(filepath.Join(dir, fileName)); err != nil {
		t.Errorf("database file: %v", err)
	}
}

// A version 1 database gains provider settings, sessions and message parts.
func TestMigratesV1(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, fileName)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	statements := []string{
		`CREATE TABLE conversations (
			id INTEGER PRIMARY KEY, position INTEGER NOT NULL,
			title TEXT NOT NULL DEFAULT '', draft TEXT NOT NULL DEFAULT '',
			updated_at INTEGER NOT NULL DEFAULT 0)`,
		`CREATE TABLE messages (
			conversation_id INTEGER NOT NULL, id INTEGER NOT NULL,
			position INTEGER NOT NULL, role INTEGER NOT NULL,
			text TEXT NOT NULL DEFAULT '', done INTEGER NOT NULL DEFAULT 0,
			err_text TEXT NOT NULL DEFAULT '',
			PRIMARY KEY (conversation_id, id))`,
		`CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`CREATE TABLE app_state (key TEXT PRIMARY KEY, value TEXT NOT NULL)`,
		`INSERT INTO conversations (id, position, title, updated_at) VALUES (1, 0, 'Old', 100)`,
		`INSERT INTO messages (conversation_id, id, position, role, text, done) VALUES (1, 1, 0, 0, 'hello', 1)`,
		`INSERT INTO messages (conversation_id, id, position, role, text, done) VALUES (1, 2, 1, 1, 'hi', 1)`,
		`INSERT INTO settings (key, value) VALUES ('base_url', 'https://old.example.com/v1')`,
		`INSERT INTO settings (key, value) VALUES ('model', 'old-model')`,
		`INSERT INTO app_state (key, value) VALUES ('selected', '1')`,
		`PRAGMA user_version = 1`,
	}
	for _, statement := range statements {
		if _, err := db.Exec(statement); err != nil {
			db.Close()
			t.Fatal(err)
		}
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		t.Fatal(err)
	}
	if version != schemaVersion {
		t.Errorf("version %d", version)
	}
	providers, err := s.LoadProviders()
	if err != nil {
		t.Fatal(err)
	}
	if len(providers) != 1 || providers[0].ID != "custom" ||
		providers[0].BaseURL != "https://old.example.com/v1" {
		t.Errorf("providers %+v", providers)
	}
	chats, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(chats.Conversations) != 1 || chats.Conversations[0].SessionID == "" {
		t.Errorf("chats %+v", chats)
	}
	if got := chats.Conversations[0].Messages[1].Text; got != "hi" {
		t.Errorf("message %q", got)
	}
	if _, err := os.Stat(path + ".v1.bak"); err != nil {
		t.Errorf("backup: %v", err)
	}
}

// An empty directory has no data directory to open.
func TestOpenWithoutDir(t *testing.T) {
	if _, err := Open(""); err == nil {
		t.Error("no error for an empty directory")
	}
}
