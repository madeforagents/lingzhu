package app

import (
	"os"
	"path/filepath"
	"testing"
)

// Conversations without a workspace use the default folder, and new chats
// keep it.
func TestDefaultWorkspace(t *testing.T) {
	a := New()
	dir := filepath.Join(t.TempDir(), a.text.DefaultWorkspaceName())
	a.setDefaultWorkspace(dir)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("default workspace was not created: %v", err)
	}
	if got := a.current().Workspace; got != dir {
		t.Errorf("workspace %q, want %q", got, dir)
	}
	if got := a.newChat().Workspace; got != dir {
		t.Errorf("new chat workspace %q, want %q", got, dir)
	}
}

// A conversation that already chose a workspace keeps it.
func TestDefaultWorkspaceKeepsChoice(t *testing.T) {
	a := New()
	chosen := t.TempDir()
	a.current().Workspace = chosen
	other := filepath.Join(t.TempDir(), a.text.DefaultWorkspaceName())
	a.setDefaultWorkspace(other)
	if got := a.current().Workspace; got != chosen {
		t.Errorf("workspace %q, want %q", got, chosen)
	}
}
