package store

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"

	_ "modernc.org/sqlite"
)

// Mode and a custom title survive a save and a load.
func TestModeAndTitleRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	conv := &agent.Conversation{
		ID: 7, Title: "Mine", TitleCustom: true, Mode: agent.ModePlan,
		UpdatedAt: time.Now(), SessionID: "ses_x", Messages: []*agent.Message{
			{ID: 1, Role: agent.RoleUser, Text: "hi", Done: true},
		},
	}
	if err := s.SaveChats(Chats{Selected: 7, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	state, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Conversations) != 1 {
		t.Fatalf("%d conversations", len(state.Conversations))
	}
	got := state.Conversations[0]
	if got.Mode != agent.ModePlan || !got.TitleCustom || got.Title != "Mine" {
		t.Errorf("loaded %+v", got)
	}
}

// A database written before mode existed loads whole, with the new columns defaulted.
func TestUpgradeAddsModeColumns(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	old := `CREATE TABLE conversations (
		id INTEGER PRIMARY KEY, position INTEGER NOT NULL, title TEXT NOT NULL DEFAULT '',
		draft TEXT NOT NULL DEFAULT '', updated_at INTEGER NOT NULL DEFAULT 0,
		model_provider TEXT NOT NULL DEFAULT '', model_id TEXT NOT NULL DEFAULT '',
		reasoning_effort TEXT NOT NULL DEFAULT '', session_id TEXT NOT NULL DEFAULT '',
		workspace TEXT NOT NULL DEFAULT '', closed INTEGER NOT NULL DEFAULT 0,
		temporary INTEGER NOT NULL DEFAULT 0, queued_json TEXT NOT NULL DEFAULT '[]',
		summary TEXT NOT NULL DEFAULT '', summary_cutoff INTEGER NOT NULL DEFAULT 0,
		instructions_json TEXT NOT NULL DEFAULT '')`
	if _, err := db.Exec(old); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO conversations (id, position, title) VALUES (3, 0, 'old chat')`); err != nil {
		t.Fatal(err)
	}
	db.Close()
	if _, err := os.Stat(filepath.Join(dir, fileName)); err != nil {
		t.Fatal(err)
	}

	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	state, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(state.Conversations) != 1 || state.Conversations[0].Title != "old chat" {
		t.Fatalf("loaded %+v", state.Conversations)
	}
	if state.Conversations[0].Mode != "" || state.Conversations[0].TitleCustom {
		t.Errorf("new columns not defaulted %+v", state.Conversations[0])
	}
}
