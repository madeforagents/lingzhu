package agent

import (
	"os"
	"path/filepath"
	"testing"
)

func TestChatsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	conv := NewConversation(7)
	conv.Title = "标题"
	conv.Draft = "草稿"
	conv.add(RoleUser, "你好", true)
	conv.add(RoleAssistant, "你好！", true)
	want := ChatState{Selected: 7, Conversations: []*Conversation{conv}}
	if err := SaveChats(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := LoadChats(dir)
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

func TestChatsMissing(t *testing.T) {
	state, err := LoadChats(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if state.Selected != 0 || len(state.Conversations) != 0 {
		t.Errorf("state %+v for a missing file", state)
	}
}

// A reply that streamed when the app quit comes back whole, and an empty
// one goes.
func TestChatsNormalize(t *testing.T) {
	dir := t.TempDir()
	data := `{
  "selected": 1,
  "conversations": [
    {"id": 1, "title": "t", "messages": [
      {"id": 1, "role": 0, "text": "问题", "done": true},
      {"id": 2, "role": 1, "text": "部分回答", "done": false},
      {"id": 3, "role": 1, "text": "", "done": false}
    ]}
  ]
}`
	if err := os.WriteFile(filepath.Join(dir, chatsFile), []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := LoadChats(dir)
	if err != nil {
		t.Fatal(err)
	}
	msgs := state.Conversations[0].Messages
	if len(msgs) != 2 {
		t.Fatalf("%d messages after loading", len(msgs))
	}
	if !msgs[1].Done || msgs[1].Text != "部分回答" {
		t.Errorf("reply %+v", msgs[1])
	}
}
