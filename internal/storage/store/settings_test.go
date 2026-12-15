package store

import (
	"slices"
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
)

// The last model comes back from a reopened database.
func TestLastModelRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := provider.Ref{Provider: "custom-1", Model: "qwen"}
	if err := s.SaveLastModel(want); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.LoadLastModel()
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Errorf("last model %+v, want %+v", got, want)
	}
}

// Recent workspaces come back in order from a reopened database.
func TestRecentWorkspacesRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{`C:\work\second`, `C:\work\first`}
	if err := s.SaveRecentWorkspaces(want); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.LoadRecentWorkspaces()
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, want) {
		t.Errorf("recent workspaces %+v, want %+v", got, want)
	}
}

// Providers come back from a reopened database.
func TestProviderRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := provider.Config{
		ID:          "custom-a1b2",
		Preset:      provider.Custom,
		Name:        "Local",
		BaseURL:     "http://127.0.0.1:11434/v1",
		ChatPath:    "/chat/completions",
		ModelsPath:  "/models",
		KeyRequired: false,
		Models: []provider.Model{{
			ID:               "qwen",
			Name:             "Qwen",
			ContextWindow:    32768,
			MaxOutput:        4096,
			Tools:            true,
			ReasoningEfforts: []string{"low", "high", "max"},
			Disabled:         true,
		}},
	}
	if err := s.SaveProvider(want); err != nil {
		t.Fatal(err)
	}
	conv := agent.NewConversation(1)
	conv.ModelProvider = want.ID
	conv.ModelID = "qwen"
	conv.ReasoningEffort = "high"
	conv.Workspace = `C:\work`
	conv.Closed = true
	if err := s.SaveChats(Chats{Selected: 1, Conversations: []*agent.Conversation{conv}}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	providers, err := s.LoadProviders()
	if err != nil {
		t.Fatal(err)
	}
	if len(providers) != 1 {
		t.Fatalf("%d providers", len(providers))
	}
	got := providers[0]
	if got.ID != want.ID || got.Preset != want.Preset || got.BaseURL != want.BaseURL ||
		len(got.Models) != 1 || got.Models[0].ID != "qwen" || !got.Models[0].Disabled ||
		len(got.Models[0].ReasoningEfforts) != 3 || got.Models[0].ReasoningEfforts[2] != "max" {
		t.Errorf("provider %+v", got)
	}
	chats, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	back := chats.Conversations[0]
	if back.ModelProvider != want.ID || back.ModelID != "qwen" || back.ReasoningEffort != "high" ||
		back.Workspace != `C:\work` || back.SessionID == "" || !back.Closed {
		t.Errorf("conversation %+v", back)
	}
}

// The catalog body and its last check survive a reopened database.
func TestCatalogCacheRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	cache := CatalogCache{
		UpdatedAt: 1700000000000,
		Digest:    "digest",
		Body:      `{"p":{"models":{"m":{"reasoning":true}}}}`,
	}
	meta := CatalogMeta{UpdatedAt: 1700000001000, Digest: "digest", ETag: `"v1"`}
	if err := s.SaveCatalogCache(cache); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCatalogMeta(meta); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	gotCache, gotMeta, found, err := s.LoadCatalogCache()
	if err != nil || !found {
		t.Fatalf("cache %+v %+v %v %v", gotCache, gotMeta, found, err)
	}
	if gotCache != cache || gotMeta != meta {
		t.Errorf("cache %+v meta %+v", gotCache, gotMeta)
	}
}

// A corrupt cached body is dropped instead of blocking the next fetch.
func TestCatalogCacheDropsCorruptBody(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES (?, ?)",
		catalogCacheKey, `{"updatedAt":1,"body":`,
	); err != nil {
		t.Fatal(err)
	}
	if _, _, found, err := s.LoadCatalogCache(); err != nil || found {
		t.Fatalf("found %v, err %v", found, err)
	}
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM app_state WHERE key = ?", catalogCacheKey).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("corrupt cache left %d rows", count)
	}
}

// A state value survives a database round trip.
func TestStateRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, ok, err := s.LoadState("windowStates"); err != nil || ok {
		t.Fatalf("state before saving: %v %v", ok, err)
	}
	if err := s.SaveState("windowStates", `{"main":{}}`); err != nil {
		t.Fatal(err)
	}
	value, ok, err := s.LoadState("windowStates")
	if err != nil || !ok || value != `{"main":{}}` {
		t.Fatalf("state %q %v %v", value, ok, err)
	}
	if err := s.SaveState("windowStates", `{"main":{"x":1}}`); err != nil {
		t.Fatal(err)
	}
	if value, _, _ := s.LoadState("windowStates"); value != `{"main":{"x":1}}` {
		t.Errorf("state was not replaced: %q", value)
	}
}

// Desktop notifications are on until the user turns them off, and the choice survives a reopen.
func TestNotificationsSetting(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	on, err := s.LoadNotifications()
	if err != nil || !on {
		t.Fatalf("default %v, %v", on, err)
	}
	if err := s.SaveNotifications(false); err != nil {
		t.Fatal(err)
	}
	on, err = s.LoadNotifications()
	if err != nil || on {
		t.Errorf("after saving off %v, %v", on, err)
	}
}
