package app

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The draft's workspace chip lists recent folders, and choosing one moves
// the conversation and the latest choice to it.
func TestWorkspaceMenu(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	alpha := filepath.Join(t.TempDir(), "alpha")
	beta := filepath.Join(t.TempDir(), "beta")
	conv := a.current()
	conv.Workspace = alpha
	a.rememberWorkspace(alpha)
	a.rememberWorkspace(beta)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if err := tt.Click("选择工作区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("alpha") || !tt.HasText("beta") || !tt.HasText("添加工作区…") {
		t.Fatalf("menu in %q", tt.Texts())
	}
	if err := tt.Click("beta"); err != nil {
		t.Fatal(err)
	}
	if conv.Workspace != beta {
		t.Errorf("workspace %q, want %q", conv.Workspace, beta)
	}
	if want := []string{beta, alpha}; !slices.Equal(a.recentWorkspaces, want) {
		t.Errorf("recent workspaces %+v, want %+v", a.recentWorkspaces, want)
	}
}

// Recent workspaces come back after the app reopens its database.
func TestRecentWorkspacesPersist(t *testing.T) {
	dir := t.TempDir()
	a := New()
	a.dataDir = dir
	alpha := filepath.Join(t.TempDir(), "alpha")
	beta := filepath.Join(t.TempDir(), "beta")
	a.rememberWorkspace(alpha)
	a.rememberWorkspace(beta)
	a.Close()

	b := New()
	b.dataDir = dir
	defer b.Close()
	if err := b.openStore(); err != nil {
		t.Fatal(err)
	}
	b.loadRecentWorkspaces()
	if want := []string{beta, alpha}; !slices.Equal(b.recentWorkspaces, want) {
		t.Errorf("reloaded %+v, want %+v", b.recentWorkspaces, want)
	}
}

// The menu includes the folders the open conversations use.
func TestSeedRecentWorkspaces(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Workspace = filepath.Join(t.TempDir(), "alpha")
	a.defaultWorkspace = filepath.Join(t.TempDir(), "fallback")
	a.seedRecentWorkspaces()
	if want := []string{conv.Workspace, a.defaultWorkspace}; !slices.Equal(a.recentWorkspaces, want) {
		t.Errorf("seeded %+v, want %+v", a.recentWorkspaces, want)
	}
	a.recentWorkspaces = []string{a.defaultWorkspace, conv.Workspace}
	a.seedRecentWorkspaces()
	if len(a.recentWorkspaces) != 2 {
		t.Errorf("seeded duplicates: %+v", a.recentWorkspaces)
	}
}

// A workspace chosen for a saved conversation is written to the database.
func TestChooseWorkspaceSavesChat(t *testing.T) {
	a := newTestApp(t)
	a.dataDir = t.TempDir()
	defer a.Close()
	if !a.send(a.current(), "hi") {
		t.Fatal("send refused")
	}
	dir := filepath.Join(t.TempDir(), "project")
	a.chooseWorkspace(a.current(), dir)
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	stored, err := a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 1 || stored.Conversations[0].Workspace != dir {
		t.Errorf("stored workspace %+v", stored.Conversations)
	}
	if len(a.recentWorkspaces) == 0 || a.recentWorkspaces[0] != dir {
		t.Errorf("recent workspaces %+v", a.recentWorkspaces)
	}
	if a.defaultWorkspace != dir {
		t.Errorf("default workspace %q, want %q", a.defaultWorkspace, dir)
	}
}
