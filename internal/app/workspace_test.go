package app

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"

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

// Conversations without a workspace use the default folder, and new chats keep it.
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

// The draft's workspace chip lists recent folders, and choosing one moves the conversation and the latest choice to it.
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

// A draft shows the workspace folder's name.
func TestDraftWorkspaceName(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Workspace = filepath.Join(t.TempDir(), "project")
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("project") {
		t.Errorf("no workspace name in %q", tt.Texts())
	}
}

// A new chat starts in the same workspace as the conversation it follows.
func TestNewChatInheritsWorkspace(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Workspace = t.TempDir()
	next := a.newChat()
	if next.Workspace != conv.Workspace {
		t.Errorf("workspace %q, want %q", next.Workspace, conv.Workspace)
	}
}

// A draft chooses its workspace between the welcome and the composer.
func TestDraftWorkspaceChoice(t *testing.T) {
	a := New()
	a.current().Workspace = filepath.Join(t.TempDir(), "project")
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	greeting, ok := tt.Find("你好，我是灵珠")
	if !ok {
		t.Fatalf("no welcome in %q", tt.Texts())
	}
	workspace, ok := tt.Find("project")
	if !ok {
		t.Fatalf("no workspace in %q", tt.Texts())
	}
	send, ok := tt.Find("发送")
	if !ok {
		t.Fatalf("no send button in %q", tt.Texts())
	}
	from, ok := tt.Find("从")
	if !ok {
		t.Fatalf("no workspace lead-in in %q", tt.Texts())
	}
	start, ok := tt.Find("开始")
	if !ok {
		t.Fatalf("no workspace lead-out in %q", tt.Texts())
	}
	if from.X+from.W > workspace.X {
		t.Errorf("workspace lead-in at x %.1f is not before it", from.X)
	}
	if start.X < workspace.X+workspace.W {
		t.Errorf("workspace lead-out at x %.1f is not after it", start.X)
	}
	if greeting.Y+greeting.H > workspace.Y {
		t.Errorf("workspace at y %.1f is not below the welcome", workspace.Y)
	}
	if workspace.Y+workspace.H > send.Y {
		t.Errorf("workspace at y %.1f is not above the composer", workspace.Y)
	}
}
