package app

import (
	"context"
	"testing"

	"lingzhu/internal/assistant/permission"

	"github.com/egoist/mygo/ui"
)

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
	if err := a.authorizeTool(context.Background(), a.current().ID, req); err != nil {
		t.Fatal(err)
	}
	if len(a.savedRules) != 1 || a.savedRules[0].Resource != "/away/file" {
		t.Errorf("saved rules %+v", a.savedRules)
	}
	if err := a.authorizeTool(context.Background(), a.current().ID, req); err != nil {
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
	if err := a.authorizeTool(context.Background(), a.current().ID, req); err != nil {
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
	a.permission.Enqueue(prompt)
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
	if a.permission.Current() != nil {
		t.Errorf("permission still open: %+v", a.permission.Current())
	}
}
