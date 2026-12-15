package store

import (
	"encoding/base64"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
)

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
