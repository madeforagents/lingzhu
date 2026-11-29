package app

import (
	"context"
	"path/filepath"
	"testing"

	"lingzhu/internal/agent"
	"lingzhu/internal/permission"

	"github.com/egoist/mygo/ui"
)

// The header shows the conversation's workspace.
func TestWorkspaceHeader(t *testing.T) {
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
	if greeting.Y+greeting.H > workspace.Y {
		t.Errorf("workspace at y %.1f is not below the welcome", workspace.Y)
	}
	if workspace.Y+workspace.H > send.Y {
		t.Errorf("workspace at y %.1f is not above the composer", workspace.Y)
	}
}

// An assistant message with a tool call draws a card with its result.
func TestToolCard(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "read it", Done: true},
		{
			ID: 2, Role: agent.RoleAssistant, Text: "checking", Done: true,
			Parts: []agent.Part{
				{Type: "text", Text: "checking", Status: agent.PartDone},
				{
					Type: "tool", Status: agent.PartDone, ToolCallID: "call_1", Tool: "read",
					Input: `{"path":"main.go"}`, Output: "package main",
				},
			},
			ToolCalls: []agent.ToolCall{{ID: "call_1", Name: "read", Arguments: `{"path":"main.go"}`}},
		},
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	for _, want := range []string{"read", "main.go", "package main"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
}

// A diff part shows added and removed lines.
func TestToolDiff(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Parts: []agent.Part{{
			Type: "tool", Status: agent.PartDone, ToolCallID: "call_1", Tool: "edit",
			Input: `{"path":"main.go"}`,
			Diff:  "--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-old\n+new\n",
		}},
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("-old") || !tt.HasText("+new") {
		t.Errorf("no diff in %q", tt.Texts())
	}
}

// A remembered approval settles the next identical request.
func TestAuthorizeToolAlways(t *testing.T) {
	a := New()
	asks := 0
	a.permissionAnswer = func(permission.Request) permission.Decision {
		asks++
		return permission.AllowAlways
	}
	req := permission.Request{
		Action:    "external_directory",
		Resources: []string{"/away/file"},
		Save:      []string{"/away/file"},
	}
	if err := a.authorizeTool(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if len(a.savedRules) != 1 || a.savedRules[0].Resource != "/away/file" {
		t.Errorf("saved rules %+v", a.savedRules)
	}
	if err := a.authorizeTool(context.Background(), req); err != nil {
		t.Fatal(err)
	}
	if asks != 1 {
		t.Errorf("asked %d times, want 1", asks)
	}
}

// Running a command needs no approval by default, as in opencode.
func TestAuthorizeToolAllowsShell(t *testing.T) {
	a := New()
	a.permissionAnswer = func(permission.Request) permission.Decision {
		t.Error("asked to approve a shell command")
		return permission.DenyOnce
	}
	req := permission.Request{
		Action:    "shell",
		Resources: []string{"go test ./..."},
		Save:      []string{"go test ./..."},
	}
	if err := a.authorizeTool(context.Background(), req); err != nil {
		t.Fatal(err)
	}
}

// The permission dialog shows the request and reports the answer.
func TestPermissionDialog(t *testing.T) {
	a := New()
	prompt := &permissionPrompt{
		action:    "shell",
		resources: []string{"go test ./..."},
		save:      []string{"go test ./..."},
		reply:     make(chan permission.Decision, 1),
	}
	a.view.permission = prompt
	a.view.permissionOpen = true
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	for _, want := range []string{"需要确认", "执行命令", "go test ./...", "本次允许", "始终允许", "拒绝"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if err := tt.Click("本次允许"); err != nil {
		t.Fatal(err)
	}
	select {
	case decision := <-prompt.reply:
		if decision != permission.AllowOnce {
			t.Errorf("decision %v", decision)
		}
	default:
		t.Error("the dialog did not answer")
	}
	if a.view.permission != nil {
		t.Errorf("permission still open: %+v", a.view.permission)
	}
}
