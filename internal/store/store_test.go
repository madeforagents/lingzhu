package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/settings"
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
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "你好", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Text: "你好！", Done: true},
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
	if back.ID != 7 || back.Title != "标题" || back.Draft != "草稿" || len(back.Messages) != 2 {
		t.Errorf("conversation %+v", back)
	}
	if back.Messages[1].Text != "你好！" || !back.Messages[1].Done {
		t.Errorf("message %+v", back.Messages[1])
	}
	if !back.UpdatedAt.Equal(conv.UpdatedAt) {
		t.Errorf("updated at %v, saved %v", back.UpdatedAt, conv.UpdatedAt)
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

// Settings come back from a reopened database.
func TestSettingsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := settings.Settings{BaseURL: "https://api.deepseek.com/v1", Model: "deepseek-chat"}
	if err := s.SaveSettings(want); err != nil {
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
	got, err := s.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("loaded %+v, want %+v", got, want)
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
	configGot, err := s.LoadSettings()
	if err != nil {
		t.Fatal(err)
	}
	if configGot.BaseURL != "https://old.example.com/v1" || configGot.Model != "old-model" {
		t.Errorf("settings %+v", configGot)
	}
	if _, err := os.Stat(filepath.Join(dir, fileName)); err != nil {
		t.Errorf("database file: %v", err)
	}
}

// An empty directory has no data directory to open.
func TestOpenWithoutDir(t *testing.T) {
	if _, err := Open(""); err == nil {
		t.Error("no error for an empty directory")
	}
}
