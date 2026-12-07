package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The search dialog filters conversations, Enter opens a result, and Escape closes it.
func TestSearchChats(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("第一个话题")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第二个话题")
	tt.Key(0, ui.KeyEnter)

	if err := tt.Click("历史会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.view.search.open.Peek() {
		t.Fatal("the search dialog did not open")
	}
	tt.Type("第一")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.view.search.open.Peek() {
		t.Error("the search stays open after choosing a result")
	}
	if got := a.current().Title; got != "第一个话题" {
		t.Errorf("chose %q after searching", got)
	}

	if err := tt.Click("历史会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("第一")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.view.search.open.Peek() || a.view.search.query.Peek() != "" {
		t.Errorf("search %v %q after Escape", a.view.search.open.Peek(), a.view.search.query.Peek())
	}

	if err := tt.Click("历史会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("不存在")
	tt.Frame()
	if !tt.HasText("没有匹配的会话") {
		t.Errorf("no empty search hint in %q", tt.Texts())
	}
	if tt.HasText("条消息") {
		t.Errorf("the search shows a message count in %q", tt.Texts())
	}
}

// A press outside the search dialog closes it.
func TestSearchOutside(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("历史会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.ClickAt(ui.Point{X: 20, Y: 20})
	tt.Frame()
	if a.view.search.open.Peek() {
		t.Error("the search stays open after a press outside")
	}
	if a.view.search.query.Peek() != "" {
		t.Errorf("query %q after closing", a.view.search.query.Peek())
	}
}

// The arrows move the search highlight, and Enter opens it.
func TestSearchKeys(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("第一个")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第二个")
	tt.Key(0, ui.KeyEnter)
	a.chats[0].UpdatedAt = time.Now().Add(-2 * time.Hour)
	a.chats[1].UpdatedAt = time.Now().Add(-time.Hour)

	if err := tt.Click("历史会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("个")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.current() != a.chats[0] {
		t.Errorf("chose %q after Down", a.current().Title)
	}
	if err := tt.Click("历史会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("个")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.current() != a.chats[1] {
		t.Errorf("chose %q after Up", a.current().Title)
	}
}
