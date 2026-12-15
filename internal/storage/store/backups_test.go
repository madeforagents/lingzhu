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
	if err := s.SaveFileBackup(5, "call1", "/ws/a.go", true, 0o600, "v1"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveFileBackup(5, "call2", "/ws/a.go", true, 0o644, "v2"); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveFileBackup(5, "call2", "/ws/b.go", false, 0, ""); err != nil {
		t.Fatal(err)
	}
	backups, err := s.LoadFileBackups(5, []string{"call1", "call2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 3 || backups[0].Path != "/ws/b.go" || backups[2].Body != "v1" || backups[2].Mode != 0o600 {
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

// CleanupFileBackups drops backups older than the cutoff.
func TestCleanupFileBackups(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	conv := &agent.Conversation{ID: 1, UpdatedAt: time.Now(), SessionID: "ses_c"}
	if err := s.SaveChats(Chats{Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveFileBackup(1, "call1", "/ws/a.go", true, 0o644, "old"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec("UPDATE file_backups SET created_at = ?", time.Now().Add(-time.Hour).UnixNano()); err != nil {
		t.Fatal(err)
	}
	if err := s.CleanupFileBackups(time.Now()); err != nil {
		t.Fatal(err)
	}
	backups, err := s.LoadFileBackups(1, []string{"call1"})
	if err != nil {
		t.Fatal(err)
	}
	if len(backups) != 0 {
		t.Errorf("backups after cleanup %+v", backups)
	}
}
