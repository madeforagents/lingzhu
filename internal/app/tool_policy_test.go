package app

import (
	"slices"
	"testing"

	"lingzhu/internal/assistant/agent"
)

// GPT-5+ models edit with patch; other models edit with edit and write.
func TestHiddenToolsForModel(t *testing.T) {
	cases := []struct {
		model string
		want  []string
	}{
		{"gpt-5", []string{"edit", "write"}},
		{"openai/gpt-5.2", []string{"edit", "write"}},
		{"GPT-5-mini", []string{"edit", "write"}},
		{"gpt-4o", []string{"patch"}},
		{"openai/gpt-oss-120b", []string{"patch"}},
		{"claude-sonnet-4", []string{"patch"}},
		{"", nil},
	}
	for _, c := range cases {
		if got := hiddenToolsForModel(c.model); !slices.Equal(got, c.want) {
			t.Errorf("hiddenToolsForModel(%q) = %v, want %v", c.model, got, c.want)
		}
	}
}

// The conversation's runtime hides the editing tools the model's policy omits.
func TestToolRuntimeHidesModelTools(t *testing.T) {
	a := newTestApp(t)
	conv := a.current()
	conv.Workspace = t.TempDir()
	conv.ModelProvider = "test"
	conv.ModelID = "gpt-5"
	names := toolNames(a.toolRuntime(conv).Tools())
	if names["edit"] || names["write"] || !names["patch"] {
		t.Errorf("gpt-5 tools: %v", names)
	}
	conv.ModelID = "test"
	names = toolNames(a.toolRuntime(conv).Tools())
	if names["patch"] || !names["edit"] || !names["write"] {
		t.Errorf("non-gpt tools: %v", names)
	}
}

func toolNames(defs []agent.ToolDef) map[string]bool {
	names := make(map[string]bool, len(defs))
	for _, def := range defs {
		names[def.Name] = true
	}
	return names
}
