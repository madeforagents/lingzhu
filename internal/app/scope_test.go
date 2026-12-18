package app

import (
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"

	"github.com/egoist/mygo/ui"
)

// Each scope wakes only its own revision, and touch wakes all of them.
func TestTouchScopesWakeOwnSignals(t *testing.T) {
	a := New()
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

// Background events wake only the scopes whose state they change.
func TestBackgroundEventScopes(t *testing.T) {
	a := New()
	chat := a.view.chatRev.Peek()
	sidebar := a.view.sidebarRev.Peek()
	preferences := a.view.preferencesRev.Peek()
	a.postEvent(messageSavedEvent{convID: 1, position: 0, message: &agent.Message{ID: 1}})
	if a.view.chatRev.Peek() != chat+1 || a.view.sidebarRev.Peek() != sidebar {
		t.Errorf("message snapshot woke chat %d, sidebar %d", a.view.chatRev.Peek()-chat, a.view.sidebarRev.Peek()-sidebar)
	}
	chat = a.view.chatRev.Peek()
	a.postEvent(notificationResultEvent{})
	if a.view.preferencesRev.Peek() != preferences+1 || a.view.chatRev.Peek() != chat {
		t.Errorf("notification result woke preferences %d, chat %d", a.view.preferencesRev.Peek()-preferences, a.view.chatRev.Peek()-chat)
	}
	before := [9]uint64{
		a.view.chatRev.Peek(), a.view.sidebarRev.Peek(), a.view.settingsRev.Peek(),
		a.view.mcpRev.Peek(), a.view.preferencesRev.Peek(), a.view.permissionRev.Peek(),
		a.view.questionRev.Peek(), a.view.secretRev.Peek(), a.view.copyRev.Peek(),
	}
	a.postEvent(mcpToolsSavedEvent{name: "demo", data: "[]"})
	after := [9]uint64{
		a.view.chatRev.Peek(), a.view.sidebarRev.Peek(), a.view.settingsRev.Peek(),
		a.view.mcpRev.Peek(), a.view.preferencesRev.Peek(), a.view.permissionRev.Peek(),
		a.view.questionRev.Peek(), a.view.secretRev.Peek(), a.view.copyRev.Peek(),
	}
	if before != after {
		t.Errorf("silent save woke views: %v -> %v", before, after)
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
