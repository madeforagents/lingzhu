package store

import (
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
)

// Backups come back newest first and delete by call.
func TestFileBackupsRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	conv := &agent.Conversation{ID: 5, UpdatedAt: time.Now(), SessionID: "ses_b"}
	if err := s.SaveChats(Chats{Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveFileBackup(5, "call1", "/ws/a.go", true, "v1"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveFileBackup(5, "call2", "/ws/a.go", true, "v2"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveFileBackup(5, "call2", "/ws/b.go", false, ""); err != nil {
		t.Fatal(err)
	}
	backups, err := s.LoadFileBackups(5, []string{"call1", "call2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 3 || backups[0].Path != "/ws/b.go" || backups[2].Body != "v1" {
		t.Fatalf("backups %+v", backups)
	}
	if err := s.DeleteFileBackups(5, []string{"call2"}); err != nil {
		t.Fatal(err)
	}
	backups, err = s.LoadFileBackups(5, []string{"call1", "call2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 1 || backups[0].ToolCallID != "call1" {
		t.Fatalf("after delete %+v", backups)
	}
}
