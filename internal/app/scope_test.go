package app

import (
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

// Each scope wakes only its own revision, and touch wakes all of them.
func TestTouchScopesWakeOwnSignals(t *testing.T) {
	a := New()
	a.rowsFor(a.current())
	counts := map[string]int{}
	tt := ui.NewTester(func() {
		ui.Watch(a.view.chatRev.Get, func(_, _ uint64) { counts["chat"]++ })
		ui.Watch(a.view.sidebarRev.Get, func(_, _ uint64) { counts["sidebar"]++ })
		ui.Watch(a.view.settingsRev.Get, func(_, _ uint64) { counts["settings"]++ })
		ui.Watch(a.view.mcpRev.Get, func(_, _ uint64) { counts["mcp"]++ })
		ui.Watch(a.view.preferencesRev.Get, func(_, _ uint64) { counts["preferences"]++ })
		ui.Watch(a.view.permissionRev.Get, func(_, _ uint64) { counts["permission"]++ })
		ui.Watch(a.view.questionRev.Get, func(_, _ uint64) { counts["question"]++ })
		ui.Watch(a.view.secretRev.Get, func(_, _ uint64) { counts["secret"]++ })
		ui.Watch(a.view.copyRev.Get, func(_, _ uint64) { counts["copy"]++ })
	}, 200, 100)
	tt.Frame()
	cases := []struct {
		scope viewScope
		name  string
	}{
		{scopeChat, "chat"},
		{scopeSidebar, "sidebar"},
		{scopeSettings, "settings"},
		{scopeMCP, "mcp"},
		{scopePreferences, "preferences"},
		{scopePermission, "permission"},
		{scopeQuestion, "question"},
		{scopeSecret, "secret"},
		{scopeCopy, "copy"},
	}
	for _, tc := range cases {
		clear(counts)
		a.touchScopes(tc.scope)
		tt.Frame()
		if counts[tc.name] != 1 || len(counts) != 1 {
			t.Errorf("%s woke %v, want only %s", tc.name, counts, tc.name)
		}
	}
	clear(counts)
	a.touch()
	tt.Frame()
	for _, tc := range cases {
		if counts[tc.name] != 1 {
			t.Errorf("touch woke %s %d times, want 1 (%v)", tc.name, counts[tc.name], counts)
		}
	}
}

// Streamed text updates one message in place without waking metadata or rebuilding rows; shape changes wake the layout.
func TestTimelineTouchScopes(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "go", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Parts: []agent.Part{
			{Type: agent.PartText, Text: "hel", Status: agent.PartStreaming},
		}},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	rows := a.rowsFor(conv)
	if len(rows) != 3 || rows[1].Parts[0].Part.Text != "hel" || rows[2].Kind != viewmodel.RowTail {
		t.Fatalf("rows %+v", rows)
	}
	messageView := rows[1].Parts[0].Message
	messagePart := rows[1].Parts[0].Part
	chat := a.view.chatRev.Peek()
	timeline := a.view.timelineRev.Peek()
	content := a.view.contentRev.Peek()
	sidebar := a.view.sidebarRev.Peek()
	message := a.view.messageRev(conv.ID, 2).Peek()

	stats := tt.Stats()
	conv.Messages[1].Parts[0].Text = "hello"
	a.touchScopes(scopeTimeline)
	if a.view.messageRev(conv.ID, 2).Peek() != message+1 {
		t.Error("message revision did not move for streamed text")
	}
	if a.view.contentRev.Peek() != content+1 {
		t.Error("content revision did not move for streamed text")
	}
	if a.view.chatRev.Peek() != chat || a.view.timelineRev.Peek() != timeline || a.view.sidebarRev.Peek() != sidebar {
		t.Errorf("text update woke metadata/timeline/sidebar: chat %d timeline %d sidebar %d",
			a.view.chatRev.Peek()-chat, a.view.timelineRev.Peek()-timeline, a.view.sidebarRev.Peek()-sidebar)
	}
	tt.Frame()
	if got := tt.Stats(); got.Made != stats.Made {
		t.Errorf("streamed text remade %d nodes, want only the text binding to update", got.Made-stats.Made)
	}
	if !tt.HasText("hello") {
		t.Errorf("streamed text did not reach the view: %q", tt.Texts())
	}
	rows = a.rowsFor(conv)
	if rows[1].Parts[0].Message != messageView || rows[1].Parts[0].Part != messagePart {
		t.Error("streamed text replaced row pointers")
	}

	conv.Messages[1].Parts[0].Status = agent.PartDone
	conv.Messages[1].Done = true
	a.touchScopes(scopeTimeline)
	if a.view.timelineRev.Peek() != timeline+1 {
		t.Error("shape change did not wake the timeline")
	}
	if a.view.chatRev.Peek() != chat+1 {
		t.Error("shape change did not wake conversation metadata")
	}
	if a.view.sidebarRev.Peek() != sidebar {
		t.Error("shape change woke the sidebar")
	}
	tt.Frame()
	if !tt.HasText("hello") {
		t.Errorf("final text missing: %q", tt.Texts())
	}
}

// Background events wake only the scopes whose state they change.
func TestBackgroundEventScopes(t *testing.T) {
	a := New()
	a.rowsFor(a.current())
	revs := func() [9]uint64 {
		return [9]uint64{
			a.view.chatRev.Peek(), a.view.timelineRev.Peek(), a.view.contentRev.Peek(),
			a.view.sidebarRev.Peek(), a.view.settingsRev.Peek(), a.view.mcpRev.Peek(),
			a.view.preferencesRev.Peek(), a.view.permissionRev.Peek(), a.view.questionRev.Peek(),
		}
	}
	before := revs()
	a.postEvent(messageSavedEvent{convID: 1, position: 0, message: &agent.Message{ID: 1}})
	if got := revs(); got != before {
		t.Errorf("a store-only save woke views: %v -> %v", before, got)
	}
	chat := a.view.chatRev.Peek()
	preferences := a.view.preferencesRev.Peek()
	a.postEvent(notificationResultEvent{})
	if a.view.preferencesRev.Peek() != preferences+1 || a.view.chatRev.Peek() != chat {
		t.Errorf("notification result woke preferences %d, chat %d", a.view.preferencesRev.Peek()-preferences, a.view.chatRev.Peek()-chat)
	}
	before = revs()
	a.postEvent(mcpToolsSavedEvent{name: "demo", data: "[]"})
	if got := revs(); got != before {
		t.Errorf("silent save woke views: %v -> %v", before, got)
	}
}

// The sidebar and the chat header follow their own scopes.
func TestChatAndSidebarScopesStaySeparate(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Temporary = false
	conv.Title = "Alpha"
	conv.TitleCustom = true
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("Alpha") {
		t.Fatalf("no title in %q", tt.Texts())
	}
	conv.Title = "Beta"
	a.touchScopes(scopeSidebar)
	tt.Frame()
	if !tt.HasText("Beta") {
		t.Error("sidebar did not refresh after its touch")
	}
	if !tt.HasText("Alpha") {
		t.Error("chat header refreshed after a sidebar-only touch")
	}
	a.touchScopes(scopeChat)
	tt.Frame()
	if tt.HasText("Alpha") {
		t.Error("chat header did not refresh after its touch")
	}
	if !tt.HasText("Beta") {
		t.Error("title disappeared after the chat touch")
	}
}

// Chat updates leave an open settings dialog alone until the settings scope wakes.
func TestChatUpdateLeavesOpenSettingsDialog(t *testing.T) {
	a := New()
	a.replaceProvider(provider.Config{
		ID: "openai", Preset: provider.OpenAI, Name: "Provider Alpha",
		BaseURL: "https://api.openai.com/v1",
	})
	a.openSettings()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("Provider Alpha") {
		t.Fatalf("no provider in %q", tt.Texts())
	}
	a.replaceProvider(provider.Config{
		ID: "openai", Preset: provider.OpenAI, Name: "Provider Beta",
		BaseURL: "https://api.openai.com/v1",
	})
	a.touchScopes(scopeChat)
	tt.Frame()
	if tt.HasText("Provider Beta") {
		t.Error("chat touch rebuilt the settings dialog")
	}
	a.touchScopes(scopeSettings)
	tt.Frame()
	if !tt.HasText("Provider Beta") {
		t.Errorf("settings touch did not rebuild the settings dialog: %q", tt.Texts())
	}
}
