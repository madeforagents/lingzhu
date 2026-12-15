package app

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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
