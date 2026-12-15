package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
)

// Renaming wins over the derived title and survives as custom.
func TestRenameChat(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	a.send(conv, "short")
	a.renameChat(conv.ID, "  My   Title ")
	if conv.Title != "My Title" || !conv.TitleCustom {
		t.Errorf("renamed %+v", conv)
	}
	if a.chatTitle(conv) != "My Title" {
		t.Errorf("sidebar title %q", a.chatTitle(conv))
	}
	a.renameChat(conv.ID, "   ")
	if conv.Title != "My Title" {
		t.Errorf("empty rename took effect: %q", conv.Title)
	}
}

// Permanent deletion drops the conversation and picks a neighbour.
func TestDeleteChatForever(t *testing.T) {
	a := newTestApp(t)
	first := a.current()
	a.send(first, "one")
	second := a.newChat()
	a.send(second, "two")
	if len(a.chats) != 2 {
		t.Fatalf("%d chats", len(a.chats))
	}
	a.deleteChatForever(second.ID)
	if len(a.chats) != 1 || a.chats[0].ID != first.ID {
		t.Fatalf("chats after delete %+v", a.chats)
	}
	if a.selected != strconv.FormatUint(first.ID, 10) {
		t.Errorf("selection %q, want the remaining chat", a.selected)
	}
}

// Forking from a message copies the prefix and shows the copy.
func TestForkChat(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	a.send(conv, "first")
	a.send(conv, "second")
	if !a.forkChat(conv.ID, conv.Messages[2].ID) {
		t.Fatal("fork refused")
	}
	if len(a.chats) != 2 {
		t.Fatalf("%d chats", len(a.chats))
	}
	forked := a.current()
	if forked == nil || forked.ID == conv.ID || len(forked.Messages) != 3 {
		t.Fatalf("forked %+v", forked)
	}
	if forked.Messages[2].Text != "second" {
		t.Errorf("fork tail %q", forked.Messages[2].Text)
	}
}

// Incremental saves keep sent, forked, and undone messages in step with the database.
func TestMessagesPersistAcrossSavePaths(t *testing.T) {
	a := newTestApp(t)
	a.dataDir = t.TempDir()
	defer a.Close()
	conv := a.current()
	if !a.send(conv, "first") {
		t.Fatal("send refused")
	}
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	stored, err := a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 1 || len(stored.Conversations[0].Messages) != 2 {
		t.Fatalf("stored after send %+v", stored.Conversations)
	}
	if !a.forkChat(conv.ID, conv.Messages[1].ID) {
		t.Fatal("fork refused")
	}
	forked := a.current()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	stored, err = a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	foundFork := false
	for _, storedConv := range stored.Conversations {
		if storedConv.ID == forked.ID {
			foundFork = len(storedConv.Messages) == 2
		}
	}
	if !foundFork {
		t.Errorf("forked messages not stored: %+v", stored.Conversations)
	}
	a.undoFrom(conv.ID, conv.Messages[1].ID)
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	stored, err = a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	for _, storedConv := range stored.Conversations {
		if storedConv.ID == conv.ID {
			if len(storedConv.Messages) != 1 || storedConv.Messages[0].Text != "first" {
				t.Errorf("undo left messages: %+v", storedConv.Messages)
			}
		}
	}
}

// A long first message gets a model-written title once the reply lands.
func TestGeneratedTitle(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	a.send(conv, "a very long first message that keeps going and going")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if conv.TitleCustom && conv.Title == testReply {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Errorf("title %q custom=%v after 3s", conv.Title, conv.TitleCustom)
}

// A short first message keeps its derived title without asking the model again.
func TestShortMessageKeepsTitle(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	a.send(conv, "tiny")
	time.Sleep(50 * time.Millisecond)
	if conv.TitleCustom || conv.Title != "tiny" {
		t.Errorf("title %+v", conv)
	}
}

// Exports carry the whole conversation in both shapes.
func TestBuildExport(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	a.send(conv, "hello there")
	md, err := buildExport(conv, exportMarkdown, "You", "Lingzhu")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(md, "# hello there") || !strings.Contains(md, "## You") || !strings.Contains(md, testReply) {
		t.Errorf("markdown export:\n%s", md)
	}
	js, err := buildExport(conv, exportJSON, "You", "Lingzhu")
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Title    string `json:"title"`
		Messages []struct {
			Role string `json:"role"`
			Text string `json:"text"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(js), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded.Title != "hello there" || len(decoded.Messages) != 2 || decoded.Messages[1].Text != testReply {
		t.Errorf("json export %+v", decoded)
	}
	if got := exportName(`a/b:c*d?x`); got != "a-b-c-d-x" {
		t.Errorf("export name %q", got)
	}
}

// Plan mode strips writing tools from the conversation's runtime.
func TestSetModeStripsTools(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	conv.Workspace = t.TempDir()
	a.setMode(conv, agent.ModePlan)
	if conv.Mode != agent.ModePlan {
		t.Fatalf("mode %q", conv.Mode)
	}
	runtime := a.toolRuntime(conv)
	if runtime == nil {
		t.Fatal("no runtime")
	}
	for _, def := range runtime.Tools() {
		if def.Name == "edit" || def.Name == "write" || def.Name == "shell" {
			t.Errorf("plan runtime offers %s", def.Name)
		}
	}
	a.setMode(conv, agent.ModeBuild)
	if conv.Mode != agent.ModeBuild {
		t.Errorf("mode back to %q", conv.Mode)
	}
}

// A typed model ID joins the provider's list and stays flagged manual.
func TestAddManualModel(t *testing.T) {
	a := newTestApp(t)
	a.view.settings.form.id = "test"
	a.view.settings.manualModel.Set("my-model")
	a.addManualModel()
	cfg, ok := a.providerByID("test")
	if !ok {
		t.Fatal("provider gone")
	}
	model, found := cfg.Model("my-model")
	if !found || !model.Manual {
		t.Fatalf("manual model %+v found=%v", model, found)
	}
	a.view.settings.manualModel.Set("my-model")
	a.addManualModel()
	cfg, _ = a.providerByID("test")
	count := 0
	for _, m := range cfg.Models {
		if m.ID == "my-model" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("manual model listed %d times", count)
	}
}

// History recall walks sent prompts and restores the draft in progress.
func TestHistoryMove(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	a.recordHistory(conv.ID, "one")
	a.recordHistory(conv.ID, "two")
	draft := a.view.draftFor(conv)
	draft.Set("wip")
	if got, ok := a.historyMove(conv, true); !ok || got != "two" {
		t.Fatalf("up ok=%v got=%q", ok, got)
	}
	if got, ok := a.historyMove(conv, true); !ok || got != "one" {
		t.Fatalf("up again ok=%v got=%q", ok, got)
	}
	if got, ok := a.historyMove(conv, false); !ok || got != "two" {
		t.Fatalf("down ok=%v got=%q", ok, got)
	}
	if got, ok := a.historyMove(conv, false); !ok || got != "wip" {
		t.Fatalf("down to draft ok=%v got=%q", ok, got)
	}
	if _, ok := a.historyMove(conv, false); ok {
		t.Error("down past the newest prompt was taken")
	}
}

// @ token parsing and accepting a suggestion into the draft.
func TestMentionFlow(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "util.go"), []byte("package sub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	conv.Workspace = dir
	a.workspaceFiles = nil
	draft := a.view.draftFor(conv)
	draft.Set("see @util")
	items := a.mentionItems(conv)
	if len(items) == 0 || items[0] != "sub/util.go" {
		t.Fatalf("items %v", items)
	}
	a.acceptMention(conv, items[0])
	if got := draft.Peek(); got != "see @sub/util.go " {
		t.Errorf("draft %q", got)
	}
	if _, _, ok := mentionToken("mail me at bob@example.com"); ok {
		t.Error("an email address read as a mention")
	}
	if _, _, ok := mentionToken("no mention"); ok {
		t.Error("plain text read as a mention")
	}
}

// Catalog prices turn token counts into dollars.
func TestCostOf(t *testing.T) {
	a := newTestApp(t)
	catalog, err := provider.ParseCatalog([]byte(`{"test":{"models":{"test":{"cost":{"input":2,"output":4,"cache_read":0.5}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	a.catalog = catalog
	ref := provider.Ref{Provider: "test", Model: "test"}
	got := a.costOf(ref, &agent.TokenUsage{Input: 2000, Output: 1000, CacheRead: 500})
	want := (1500*2 + 1000*4 + 500*0.5) / 1_000_000
	if got != want {
		t.Errorf("cost %v want %v", got, want)
	}
	if got := a.costOf(ref, nil); got != 0 {
		t.Errorf("nil tokens cost %v", got)
	}
	// Anthropic-style input excludes cache reads, so it is billed as plain input.
	got = a.costOf(ref, &agent.TokenUsage{Input: 100, CacheRead: 5000})
	want = (100*2 + 5000*0.5) / 1_000_000
	if got != want {
		t.Errorf("cache-exclusive input cost %v want %v", got, want)
	}
}
