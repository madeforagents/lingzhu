package app

import (
	"path/filepath"
	"strings"
	"testing"

	"lingzhu/internal/agent"

	"github.com/egoist/mygo/ui"
)

// A notice draws as a quiet line in the conversation.
func TestInstructionsNoticeRow(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID:   1,
		Role: agent.RoleNotice,
		Text: a.text.InstructionsUpdated("AGENTS.md"),
		Done: true,
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.InstructionsUpdated("AGENTS.md")) {
		t.Errorf("no notice in %q", tt.Texts())
	}
}

// Changed files inside the workspace are named relative to it.
func TestInstructionNoticePaths(t *testing.T) {
	a := New()
	workspace := t.TempDir()
	path := filepath.Join(workspace, "AGENTS.md")
	got := a.instructionNotice(workspace, agent.InstructionChange{Changed: []string{path}})
	if !strings.Contains(got, "AGENTS.md") {
		t.Errorf("notice %q", got)
	}
}
