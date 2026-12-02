package app

import (
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/storage/store"

	"github.com/egoist/mygo/ui"
)

// A new conversation is kept as a draft and becomes a saved session with its first message.
func TestDraftChat(t *testing.T) {
	a := newTestApp(t)
	a.dataDir = t.TempDir()
	defer a.Close()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	a.saveChats()
	stored, err := a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 1 || !stored.Conversations[0].Temporary {
		t.Fatalf("drafts %+v", stored.Conversations)
	}
	if !a.send(a.current(), "开始会话") {
		t.Fatal("send refused")
	}
	reply := a.current().Messages[1]
	if reply.Meta == nil || reply.Meta.Provider != "test" || reply.Meta.Model != "test" {
		t.Errorf("reply meta %+v", reply.Meta)
	}
	steps, err := a.store.LoadSteps(a.current().ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 1 || steps[0].Kind != agent.StepChat || steps[0].Status != agent.StepDone ||
		steps[0].MessageID != reply.ID || steps[0].ID != reply.Meta.StepID {
		t.Errorf("steps %+v", steps)
	}
	if a.current().Temporary {
		t.Error("the sent conversation is still temporary")
	}
	stored, err = a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 1 || stored.Conversations[0].Temporary ||
		stored.Conversations[0].Title != "开始会话" {
		t.Errorf("saved conversations %+v", stored.Conversations)
	}
}

// Unsent text typed in a draft comes back after a restart, as opencode keeps a prompt it has not sent.
func TestDraftTextPersists(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("还没发送的内容")
	if got := a.current().Draft; got != "还没发送的内容" {
		t.Fatalf("draft %q", got)
	}
	a.Close()

	b := New()
	b.dataDir = a.dataDir
	defer b.Close()
	if err := b.openStore(); err != nil {
		t.Fatal(err)
	}
	b.loadChats()
	if len(b.chats) != 1 || !b.chats[0].Temporary || b.chats[0].Draft != "还没发送的内容" {
		t.Fatalf("restored chats %+v", b.chats)
	}
	if b.current() != b.chats[0] {
		t.Errorf("restored draft is not chosen")
	}
}

// Unsent text in a saved conversation comes back too, as opencode keeps every prompt it has not sent.
func TestChatDraftPersists(t *testing.T) {
	a := newTestApp(t)
	a.dataDir = t.TempDir()
	if !a.send(a.current(), "第一条") {
		t.Fatal("send refused")
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("下一条还没发")
	if got := a.current().Draft; got != "下一条还没发" {
		t.Fatalf("draft %q", got)
	}
	a.Close()

	b := New()
	b.dataDir = a.dataDir
	defer b.Close()
	if err := b.openStore(); err != nil {
		t.Fatal(err)
	}
	b.loadChats()
	if len(b.chats) != 1 || b.chats[0].Draft != "下一条还没发" || len(b.chats[0].Messages) != 2 {
		t.Fatalf("restored chats %+v", b.chats)
	}
}

// Closing a draft forgets its text, as closing a draft tab in opencode removes what it kept.
func TestCloseDraftForgetsText(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("临时内容")
	a.closeChat(a.current().ID)
	if len(a.chats) != 0 {
		t.Fatalf("chats after closing the draft: %+v", a.chats)
	}
	stored, err := a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 0 {
		t.Errorf("drafts after close: %+v", stored.Conversations)
	}
}

// Closing the last draft leaves an empty view, not another conversation.
func TestCloseLastDraft(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	a.closeChat(a.current().ID)
	if len(a.chats) != 0 || a.current() != nil {
		t.Fatalf("chats after closing the last draft: %+v", a.chats)
	}
	tt.Frame()
	if !tt.HasText(a.text.NoChats()) {
		t.Errorf("no empty view in %q", tt.Texts())
	}
	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.chats) != 1 || !a.current().Temporary {
		t.Errorf("new chat after empty view: %+v", a.chats)
	}
}

// Typing pauses before the draft is written, so a fast typist writes the database once instead of on every key.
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
	if len(a.drafts) != 1 {
		t.Fatalf("%d drafts waiting", len(a.drafts))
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
