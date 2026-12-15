package app

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"

	"github.com/egoist/mygo/ui"
)

// Templates fill positional arguments, run shell blocks through the given runner, and append bare arguments.
func TestExpandCommand(t *testing.T) {
	cmd := slashCommand{Name: "review", Template: "Review $1 in $2.\nContext: $ARGUMENTS\nNow: !`git status`"}
	got := expandCommand(cmd, `main.go "my file.go"`, func(command string) string {
		return "ran[" + command + "]"
	})
	want := "Review main.go in my file.go.\nContext: main.go \"my file.go\"\nNow: ran[git status]"
	if got != want {
		t.Errorf("expanded %q, want %q", got, want)
	}
	bare := expandCommand(slashCommand{Name: "x", Template: "Do it"}, "extra words", nil)
	if bare != "Do it\n\nextra words" {
		t.Errorf("bare append %q", bare)
	}
	args := splitCommandArgs(`a "b c" 'd e'`)
	if strings.Join(args, "|") != "a|b c|d e" {
		t.Errorf("args %q", args)
	}
	mcpArgs := []string{"--flag", "value with spaces", `say "hi"`, ""}
	if got := splitCommandArgs(formatMCPArgs(mcpArgs)); !slices.Equal(got, mcpArgs) {
		t.Errorf("MCP args round trip %q", got)
	}
	headers := map[string]string{"Authorization": "Bearer token", "X-Test": "yes"}
	if got := parseMCPHeaders(formatMCPHeaders(headers)); !maps.Equal(got, headers) {
		t.Errorf("MCP headers round trip %q", got)
	}
}

// Built-in commands run as app actions without reaching the model.
func TestBuiltinSlashCommand(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	if !a.send(conv, "/plan") || conv.Mode != agent.ModePlan {
		t.Errorf("mode %q after /plan", conv.Mode)
	}
	if !a.send(conv, "/build") || conv.Mode != agent.ModeBuild {
		t.Errorf("mode %q after /build", conv.Mode)
	}
	if !a.send(conv, "/new") {
		t.Fatal("send refused /new")
	}
	if len(conv.Messages) != 0 {
		t.Errorf("built-in command added messages %+v", conv.Messages)
	}
	if current := a.current(); current == nil || current.ID == conv.ID {
		t.Errorf("current %+v after /new", current)
	}
}

// Slash suggestions list matching built-ins and workspace commands, built-ins first.
func TestCommandSuggestions(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	conv.Workspace = t.TempDir()
	path := filepath.Join(conv.Workspace, ".lingzhu", "commands", "review.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("---\ndescription: review a file\n---\nReview it.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	items := a.commandSuggestions(conv, "mo")
	if len(items) != 1 || items[0].Name != "model" || items[0].Description != a.text.Model() {
		t.Errorf("model suggestions %+v", items)
	}
	items = a.commandSuggestions(conv, "")
	names := make([]string, len(items))
	for i, item := range items {
		names[i] = item.Name
	}
	if !slices.Contains(names, "new") || !slices.Contains(names, "review") {
		t.Errorf("suggestions %q", names)
	}
	if names[0] != "new" || names[len(names)-1] != "review" {
		t.Errorf("suggestion order %q", names)
	}
	if _, ok := commandToken("/model x"); ok {
		t.Error("arguments ended the command token")
	}
	if query, ok := commandToken("/mod"); !ok || query != "mod" {
		t.Errorf("token %q, %v", query, ok)
	}
}

// The composer lists slash commands while the draft starts with one.
func TestSlashCommandPalette(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	a.view.draftFor(a.current()).Set("/")
	tt.Frame()
	if !tt.HasText("/new") || !tt.HasText("/model") {
		t.Errorf("no slash commands in %q", tt.Texts())
	}
	a.view.draftFor(a.current()).Set("/mod")
	tt.Frame()
	if !tt.HasText("/model") || tt.HasText("/new") {
		t.Errorf("filtered slash commands %q", tt.Texts())
	}
}

// A /name prompt expands before it reaches the conversation, and history keeps the typed words.
func TestSendExpandsSlashCommand(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	dir := t.TempDir()
	conv.Workspace = dir
	path := filepath.Join(dir, ".lingzhu", "commands", "team", "review.md")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("---\ndescription: review a file\n---\nReview $1 carefully.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !a.send(conv, "/team/review main.go") {
		t.Fatal("send refused")
	}
	if len(conv.Messages) != 2 || conv.Messages[0].Text != "Review main.go carefully." {
		t.Fatalf("messages %+v", conv.Messages)
	}
	if entries := a.historyFor(conv.ID).entries; len(entries) != 1 || entries[0] != "/team/review main.go" {
		t.Errorf("history %q", entries)
	}
	// An unknown command is just a message.
	if cmd, _, ok := a.slashCommandFor(conv, "/nope hi"); ok {
		t.Errorf("unknown command matched %+v", cmd)
	}
}
