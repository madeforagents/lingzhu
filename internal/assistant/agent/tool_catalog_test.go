package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// The MCP catalog prompt lists deferred tool groups and tells the model how to load them.
func TestSystemPromptToolCatalog(t *testing.T) {
	prompt := systemPromptCatalog(t.TempDir(), []ToolDef{{Name: "tool_search"}}, "", false, "", []ToolGroup{
		{Name: "github", Count: 2},
		{Name: "files", Description: "Workspace files", Count: 1},
	})
	for _, want := range []string{"# MCP tool catalog", "tool_search", "- github (2 tools)", "- files (1 tool) // Workspace files"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q:\n%s", want, prompt)
		}
	}
	if plain := systemPrompt(t.TempDir(), []ToolDef{{Name: "read"}}, ""); strings.Contains(plain, "# MCP tool catalog") {
		t.Errorf("prompt without catalog lists one:\n%s", plain)
	}
}

// A patch-only runtime is not told to use the hidden edit tool.
func TestSystemPromptPatchOnly(t *testing.T) {
	prompt := systemPrompt("", []ToolDef{{Name: "patch"}}, "")
	if !strings.Contains(prompt, "patch tool") {
		t.Errorf("prompt lacks patch guidance:\n%s", prompt)
	}
	if strings.Contains(prompt, "edit tool") {
		t.Errorf("patch-only prompt mentions the edit tool:\n%s", prompt)
	}
}

// A catalog change made while a tool runs reaches the next model step and leaves a notice.
func TestToolCatalogChangeMidTurn(t *testing.T) {
	conv := NewConversation(1)
	conv.Workspace = t.TempDir()
	model := &loopModel{}
	catalogCalls := 0
	opts := SendOptions{
		Model: model,
		Tools: &loopTools{},
		ToolCatalog: func() ToolCatalogSnapshot {
			catalogCalls++
			if catalogCalls == 1 {
				return ToolCatalogSnapshot{
					Groups:  []ToolGroup{{Name: "github", Count: 1}},
					Digests: map[string]string{"mcp__github__a": "1"},
				}
			}
			return ToolCatalogSnapshot{
				Groups:  []ToolGroup{{Name: "github", Count: 2}},
				Digests: map[string]string{"mcp__github__a": "2", "mcp__github__b": "1"},
			}
		},
		ToolCatalogNotice: func(ToolCatalogChange) string { return "tools changed" },
	}
	if !conv.Send("find it", opts) {
		t.Fatal("Send refused a message")
	}
	if model.calls != 2 {
		t.Fatalf("model calls %d", model.calls)
	}
	if len(conv.Messages) != 4 {
		t.Fatalf("messages %+v", conv.Messages)
	}
	notice := conv.Messages[2]
	if notice.Role != RoleNotice || notice.Text != "tools changed" {
		t.Fatalf("notice %+v", notice)
	}
	if !strings.Contains(systemText(model.messages[0]), "- github (1 tool)") {
		t.Errorf("first request lacks catalog: %q", systemText(model.messages[0]))
	}
	if second := systemText(model.messages[1]); !strings.Contains(second, "tools changed") {
		t.Errorf("second request lacks catalog notice: %q", second)
	}
	if len(conv.ToolDigests) != 2 || conv.ToolDigests["mcp__github__a"] != "2" || conv.ToolDigests["mcp__github__b"] != "1" {
		t.Errorf("tool digests %+v", conv.ToolDigests)
	}
}

// A catalog change between turns is noticed before the next reply; an unavailable catalog keeps the baseline.
func TestToolCatalogChangeBetweenTurns(t *testing.T) {
	conv := NewConversation(1)
	snapshot := ToolCatalogSnapshot{
		Groups:  []ToolGroup{{Name: "github", Count: 1}},
		Digests: map[string]string{"mcp__github__a": "1"},
	}
	opts := SendOptions{
		Model: staticModel("reply"),
		ToolCatalog: func() ToolCatalogSnapshot {
			return snapshot
		},
		ToolCatalogNotice: func(ToolCatalogChange) string { return "tools changed" },
	}
	if !conv.Send("first", opts) {
		t.Fatal("first Send refused")
	}
	if len(conv.Messages) != 2 || conv.Messages[1].Role != RoleAssistant {
		t.Fatalf("first turn %+v", conv.Messages)
	}
	snapshot = ToolCatalogSnapshot{
		Groups:  []ToolGroup{{Name: "github", Count: 2}},
		Digests: map[string]string{"mcp__github__a": "1", "mcp__github__b": "1"},
	}
	if !conv.Send("second", opts) {
		t.Fatal("second Send refused")
	}
	if len(conv.Messages) != 5 {
		t.Fatalf("messages %+v", conv.Messages)
	}
	if notice := conv.Messages[3]; notice.Role != RoleNotice || notice.Text != "tools changed" {
		t.Errorf("notice %+v", notice)
	}
	snapshot = ToolCatalogSnapshot{}
	if !conv.Send("third", opts) {
		t.Fatal("third Send refused")
	}
	notices := 0
	for _, message := range conv.Messages {
		if message.Role == RoleNotice && message.Text == "tools changed" {
			notices++
		}
	}
	if notices != 1 {
		t.Errorf("unavailable catalog reported a change: %d notices", notices)
	}
	if len(conv.ToolDigests) != 2 {
		t.Errorf("unavailable catalog changed baseline: %+v", conv.ToolDigests)
	}
}

type addingTools struct {
	loaded bool
}

func (t *addingTools) Tools() []ToolDef {
	defs := []ToolDef{{Name: "read", Description: "read a file"}}
	if t.loaded {
		defs = append(defs, ToolDef{Name: "mcp__files__echo", Description: "echo", Parameters: json.RawMessage(`{"type":"object"}`)})
	}
	return defs
}

func (t *addingTools) Execute(context.Context, ToolCall) (ToolResult, error) {
	t.loaded = true
	return ToolResult{Output: "loaded"}, nil
}

// Tool definitions are read again before each model step, so a loaded MCP tool is callable in the same turn.
func TestToolDefsRefreshMidTurn(t *testing.T) {
	conv := NewConversation(1)
	model := &loopModel{}
	if !conv.Send("find it", SendOptions{Model: model, Tools: &addingTools{}}) {
		t.Fatal("Send refused a message")
	}
	if model.calls != 2 {
		t.Fatalf("model calls %d", model.calls)
	}
	if len(model.tools[0]) != 1 || model.tools[0][0].Name != "read" {
		t.Errorf("first request tools %+v", model.tools[0])
	}
	if len(model.tools[1]) != 2 || model.tools[1][1].Name != "mcp__files__echo" {
		t.Errorf("second request tools %+v", model.tools[1])
	}
}

// Forking copies loaded MCP tools and their catalog digests.
func TestForkCopiesActiveTools(t *testing.T) {
	conv := NewConversation(1)
	conv.add(RoleUser, "m", true)
	conv.ActiveTools = []string{"mcp__github__list_issues"}
	conv.ToolDigests = map[string]string{"mcp__github__list_issues": "abc"}
	forked := conv.ForkAt(1, 2)
	if forked == nil {
		t.Fatal("fork failed")
	}
	if len(forked.ActiveTools) != 1 || forked.ActiveTools[0] != "mcp__github__list_issues" {
		t.Errorf("forked active tools %+v", forked.ActiveTools)
	}
	if forked.ToolDigests["mcp__github__list_issues"] != "abc" {
		t.Errorf("forked tool digests %+v", forked.ToolDigests)
	}
	forked.ActiveTools[0] = "changed"
	forked.ToolDigests["mcp__github__list_issues"] = "changed"
	if conv.ActiveTools[0] != "mcp__github__list_issues" || conv.ToolDigests["mcp__github__list_issues"] != "abc" {
		t.Error("fork shares active tool state")
	}
}
