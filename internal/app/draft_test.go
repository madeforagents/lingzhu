package app

import (
	"testing"
	"time"

	"lingzhu/internal/store"

	"github.com/egoist/mygo/ui"
)

// Typing pauses before the draft is written, so a fast typist writes the
// database once instead of on every key.
func TestDraftSaveDebounced(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("a")
	tt.Type("b")
	tt.Type("c")
	if len(a.view.draftSaves) != 1 {
		t.Fatalf("%d drafts waiting", len(a.view.draftSaves))
	}
	stored, err := a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 0 {
		t.Fatalf("a draft was written before typing paused: %+v", stored.Conversations)
	}
}

// A draft is written once typing pauses.
func TestDraftSaveAfterPause(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("paused")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		stored, err := a.store.LoadChats()
		if err != nil {
			t.Fatal(err)
		}
		if len(stored.Conversations) == 1 && stored.Conversations[0].Draft == "paused" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the draft was never written after the pause")
}

// Closing the app writes a draft still waiting, so nothing is lost.
func TestDraftSaveOnClose(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("unsent")
	a.Close()

	s, err := store.Open(a.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	stored, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 1 || stored.Conversations[0].Draft != "unsent" {
		t.Errorf("draft after close: %+v", stored.Conversations)
	}
}

// Closing a draft drops its pending write, so it does not come back.
func TestDraftSaveCanceledOnClose(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("temporary")
	a.closeChat(a.current().ID)
	time.Sleep(draftDelay + 300*time.Millisecond)
	stored, err := a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 0 {
		t.Errorf("a closed draft came back: %+v", stored.Conversations)
	}
}
