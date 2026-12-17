package app

import (
	"slices"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"
)

// A tool catalog change notice names the MCP tools that appeared, changed or left.
func TestToolCatalogNotice(t *testing.T) {
	a := New()
	got := a.toolCatalogNotice(agent.ToolCatalogChange{
		Added:   []string{"mcp__github__list_issues"},
		Changed: []string{"mcp__github__create_issue"},
		Removed: []string{"mcp__files__delete"},
	})
	for _, want := range []string{"mcp__github__list_issues", "mcp__github__create_issue", "mcp__files__delete"} {
		if !strings.Contains(got, want) {
			t.Errorf("notice %q lacks %q", got, want)
		}
	}
	if empty := a.toolCatalogNotice(agent.ToolCatalogChange{}); empty != "" {
		t.Errorf("empty change notice %q", empty)
	}
}

// A conversation's loaded MCP tools seed its next runtime.
func TestToolRuntimeSeedsActiveTools(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	conv.Workspace = t.TempDir()
	conv.ActiveTools = []string{"mcp__github__list_issues"}
	runtime := a.toolRuntime(conv)
	if runtime == nil {
		t.Fatal("no runtime")
	}
	if got := runtime.ActiveTools(); !slices.Equal(got, conv.ActiveTools) {
		t.Errorf("runtime active tools %v", got)
	}
}
