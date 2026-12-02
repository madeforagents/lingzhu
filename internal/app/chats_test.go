package app

import (
	"testing"

	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

// Enter sends the draft, and the reply, whole without a window, shows.
func TestSendMessage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("介绍一下你自己")
	tt.Key(0, ui.KeyEnter)

	conv := a.current()
	if conv.Draft != "" {
		t.Errorf("draft %q after sending", conv.Draft)
	}
	if len(conv.Messages) != 2 {
		t.Fatalf("%d messages after sending", len(conv.Messages))
	}
	if got := conv.Messages[0].Text; got != "介绍一下你自己" {
		t.Errorf("sent %q", got)
	}
	if conv.Title == "" {
		t.Error("no title from the first message")
	}
	if !conv.Messages[1].Done {
		t.Error("the reply streams without a window")
	}
	if !textsContain(tt.Texts(), "介绍一下你自己") {
		t.Errorf("no message in %q", tt.Texts())
	}
	if !textsContain(tt.Texts(), testReply) {
		t.Errorf("no reply in %q", tt.Texts())
	}
}

// A new conversation empties the chat pane and adds a sidebar item.
func TestNewChat(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("第一条消息")
	tt.Key(0, ui.KeyEnter)

	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	if len(a.chats) != 2 {
		t.Fatalf("%d conversations after the click", len(a.chats))
	}
	if a.current() != a.chats[1] {
		t.Error("the new conversation is not the chosen one")
	}
	if !tt.HasText("你好，我是灵珠") {
		t.Errorf("no welcome in %q", tt.Texts())
	}
}

// A conversation sent in one run comes back in the next.
func TestChatsPersist(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t)
	a.dataDir = dir
	defer a.Close()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("记住这条")
	tt.Key(0, ui.KeyEnter)

	b := New()
	b.dataDir = dir
	defer b.Close()
	b.loadChats()
	if len(b.chats) != 1 {
		t.Fatalf("%d conversations after loading", len(b.chats))
	}
	conv := b.current()
	if conv.Title != "记住这条" {
		t.Errorf("title %q after loading", conv.Title)
	}
	if len(conv.Messages) != 2 {
		t.Fatalf("%d messages after loading", len(conv.Messages))
	}
	if got := conv.Messages[0].Text; got != "记住这条" {
		t.Errorf("message %q after loading", got)
	}
	if conv.Streaming() {
		t.Error("a loaded reply still streams")
	}
}

// Closing a saved conversation hides it and keeps the chosen open one.
func TestCloseChat(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("第一个")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第二个")
	tt.Key(0, ui.KeyEnter)

	first := a.chats[0]
	if err := tt.RightClick("第一个"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("关闭对话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.chats) != 2 || !first.Closed {
		t.Fatalf("chats after closing: %+v", a.chats)
	}
	if got := a.current().Title; got != "第二个" {
		t.Errorf("chose %q after closing", got)
	}
	if err := tt.RightClick("第二个"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("关闭对话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.current() != nil || !a.chats[1].Closed {
		t.Fatalf("after closing the last open chat: %+v", a.chats)
	}
	if !tt.HasText(a.text.NoChats()) {
		t.Errorf("no empty view in %q", tt.Texts())
	}
	a.view.search.query = "第一个"
	results := viewmodel.SearchResults(a.chats, a.view.search.query, a.text)
	if len(results) != 1 || results[0] != first {
		t.Fatalf("search results %+v", results)
	}
	a.chooseSearchResult(first)
	if first.Closed || a.current() != first {
		t.Errorf("closed chat was not reopened: %+v", first)
	}
}

// Closing the last saved conversation keeps it in the database, and search reopens it.
func TestCloseLastSavedChat(t *testing.T) {
	a := newTestApp(t)
	a.dataDir = t.TempDir()
	defer a.Close()
	if !a.send(a.current(), "只有一个") {
		t.Fatal("send refused")
	}
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	if stored, err := a.store.LoadChats(); err != nil || len(stored.Conversations) != 1 {
		t.Fatalf("stored before close: %+v, %v", stored, err)
	}
	closed := a.current()
	a.closeChat(closed.ID)
	if a.current() != nil || len(a.chats) != 1 || !closed.Closed {
		t.Fatalf("after close: %+v", a.chats)
	}
	stored, err := a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 1 || !stored.Conversations[0].Closed {
		t.Errorf("saved conversations after close: %+v", stored.Conversations)
	}
	a.view.search.query = "只有一个"
	results := viewmodel.SearchResults(a.chats, a.view.search.query, a.text)
	if len(results) != 1 || results[0] != closed {
		t.Fatalf("search results %+v", results)
	}
	a.chooseSearchResult(closed)
	if closed.Closed || a.current() != closed {
		t.Errorf("closed chat was not reopened: %+v", closed)
	}
	stored, err = a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 1 || stored.Conversations[0].Closed {
		t.Errorf("reopened conversation was not saved: %+v", stored.Conversations)
	}
}

// Hovering a conversation shows a close button.
func TestHoverCloseChat(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("要关闭的会话")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("保留的会话")
	tt.Key(0, ui.KeyEnter)
	rect, ok := tt.Find("要关闭的会话")
	if !ok {
		t.Fatal("conversation not found")
	}
	tt.Move(rect.X+20, rect.Y+rect.H/2)
	tt.Frame()
	if err := tt.Click("×"); err != nil {
		t.Fatal(err)
	}
	if len(a.chats) != 2 || !a.chats[0].Closed || a.current().Title != "保留的会话" {
		t.Errorf("chats after hover close: %+v", a.chats)
	}
}
