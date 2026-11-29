package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// textsContain reports whether any text the view shows contains s.
func textsContain(texts []string, s string) bool {
	for _, text := range texts {
		if strings.Contains(text, s) {
			return true
		}
	}
	return false
}

// Enter sends the draft, and the reply, whole without a window, shows.
func TestSendMessage(t *testing.T) {
	a := New()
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
	if !textsContain(tt.Texts(), "本地演示") {
		t.Errorf("no reply in %q", tt.Texts())
	}
}

// A new conversation empties the chat pane and adds a sidebar item.
func TestNewChat(t *testing.T) {
	a := New()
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

// The settings menu opens the model dialog, which saves its fields.
func TestSettings(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("模型"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("模型设置") {
		t.Fatalf("no dialog in %q", tt.Texts())
	}
	tt.Type("https://api.example.com/v1")
	if err := tt.Click("模型"); err != nil {
		t.Fatal(err)
	}
	tt.Type("example-model")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if a.view.settingsOpen {
		t.Fatalf("dialog stays open: %q", a.settingsErr)
	}
	if a.settings.BaseURL != "https://api.example.com/v1" || a.settings.Model != "example-model" {
		t.Errorf("settings %+v", a.settings)
	}
	if a.model == nil {
		t.Error("no model after saving settings")
	}
}

// Saving one field without the other says so and keeps the dialog open.
func TestSettingsValidation(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("模型"); err != nil {
		t.Fatal(err)
	}
	tt.Type("https://api.example.com/v1")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	if !a.view.settingsOpen {
		t.Error("the dialog closed on an invalid form")
	}
	if a.settingsErr == "" {
		t.Error("no error for a missing model")
	}
}

// Settings opens a menu upward, with Appearance and Model.
func TestSettingsMenu(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	if len(menu) != 3 || menu[0] != "偏好设置" || menu[1] != "外观" || menu[2] != "模型" {
		t.Fatalf("menu %q", menu)
	}
}

// Appearance opens its dialog, which says its options are coming.
func TestAppearanceDialog(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("外观"); err != nil {
		t.Fatal(err)
	}
	if !a.view.appearanceOpen {
		t.Fatal("the appearance dialog did not open")
	}
	if !tt.HasText("外观设置暂未提供") {
		t.Errorf("no placeholder in %q", tt.Texts())
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	if a.view.appearanceOpen {
		t.Error("the appearance dialog stays open")
	}
}

// Preferences switches the interface language at once.
func TestPreferencesLanguage(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("偏好设置"); err != nil {
		t.Fatal(err)
	}
	if !a.view.preferencesOpen {
		t.Fatal("the preferences dialog did not open")
	}
	if err := tt.Click("English"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.view.language; got != "en" {
		t.Errorf("language %q after choosing English", got)
	}
	if !tt.HasText("New chat") {
		t.Errorf("no English interface in %q", tt.Texts())
	}
	if err := tt.Click("简体中文"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.view.language; got != "zh-Hans" {
		t.Errorf("language %q after choosing Chinese", got)
	}
	if !tt.HasText("新建对话") {
		t.Errorf("no Chinese interface in %q", tt.Texts())
	}
}

// The demo reply follows the interface language, with its code braces
// unescaped.
func TestDemoReplyLocalized(t *testing.T) {
	a := New()
	a.setLanguage("en")
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("hello")
	tt.Key(0, ui.KeyEnter)
	conv := a.current()
	if len(conv.Messages) != 2 {
		t.Fatalf("%d messages after sending", len(conv.Messages))
	}
	reply := conv.Messages[1].Text
	if !strings.Contains(reply, "### Local demo") {
		t.Errorf("reply %q", reply)
	}
	if !strings.Contains(reply, "func main() {") || !strings.Contains(reply, "\n}") {
		t.Errorf("code braces missing in %q", reply)
	}
	if !strings.Contains(reply, "| Capability | Status |") {
		t.Errorf("table missing in %q", reply)
	}
}

// A conversation sent in one run comes back in the next.
func TestChatsPersist(t *testing.T) {
	dir := t.TempDir()
	a := New()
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

// The search dialog filters conversations, Enter opens a result, and
// Escape closes it.
func TestSearchChats(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("第一个话题")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第二个话题")
	tt.Key(0, ui.KeyEnter)

	if err := tt.Click("搜索会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.view.searchOpen {
		t.Fatal("the search dialog did not open")
	}
	tt.Type("第一")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.view.searchOpen {
		t.Error("the search stays open after choosing a result")
	}
	if got := a.current().Title; got != "第一个话题" {
		t.Errorf("chose %q after searching", got)
	}

	if err := tt.Click("搜索会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("第一")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.view.searchOpen || a.view.searchQuery != "" {
		t.Errorf("search %v %q after Escape", a.view.searchOpen, a.view.searchQuery)
	}

	if err := tt.Click("搜索会话"); err != nil {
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
	if err := tt.Click("搜索会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.ClickAt(20, 20)
	tt.Frame()
	if a.view.searchOpen {
		t.Error("the search stays open after a press outside")
	}
	if a.view.searchQuery != "" {
		t.Errorf("query %q after closing", a.view.searchQuery)
	}
}

// The relative time of a result follows OpenCode's short wording.
func TestRelativeTime(t *testing.T) {
	a := New()
	now := time.Now()
	cases := []struct {
		at   time.Time
		want string
	}{
		{now, "刚刚"},
		{now.Add(-2 * time.Minute), "2分钟前"},
		{now.Add(-3 * time.Hour), "3小时前"},
		{now.Add(-2 * 24 * time.Hour), "2天前"},
	}
	for _, c := range cases {
		if got := a.relativeTime(c.at); got != c.want {
			t.Errorf("%v: %q", c.at, got)
		}
	}
	if got := a.relativeTime(time.Time{}); got != "" {
		t.Errorf("zero time says %q", got)
	}
}

// The arrows move the search highlight, and Enter opens it.
func TestSearchKeys(t *testing.T) {
	a := New()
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

	if err := tt.Click("搜索会话"); err != nil {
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
	if err := tt.Click("搜索会话"); err != nil {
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

// The search matches labels without case and message text, and shows every
// conversation for an empty query.
func TestSearchResults(t *testing.T) {
	a := New()
	a.current().Title = "Go 并发"
	a.newChat().Title = "SQL 索引"
	a.view.searchQuery = "sql"
	if got := a.searchResults(); len(got) != 1 || got[0].Title != "SQL 索引" {
		t.Fatalf("search results %+v", got)
	}
	a.view.searchQuery = "不存在"
	if got := a.searchResults(); len(got) != 0 {
		t.Fatalf("%d results for a missing query", len(got))
	}
	a.view.searchQuery = ""
	if got := a.searchResults(); len(got) != 2 {
		t.Fatalf("%d results for an empty query", len(got))
	}
	if !a.send(a.current(), "讨论并发安全") {
		t.Fatal("could not send")
	}
	a.view.searchQuery = "并发安全"
	got := a.searchResults()
	if len(got) != 1 || got[0].Title != "SQL 索引" {
		t.Fatalf("search results %+v", got)
	}
}

// The sidebar's context menu deletes a conversation and keeps the chosen
// one.
func TestDeleteChat(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("第一个")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第二个")
	tt.Key(0, ui.KeyEnter)

	if err := tt.RightClick("第一个"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("删除对话"); err != nil {
		t.Fatal(err)
	}
	if len(a.chats) != 1 {
		t.Fatalf("%d conversations after deleting", len(a.chats))
	}
	if got := a.current().Title; got != "第二个" {
		t.Errorf("chose %q after deleting", got)
	}
}
