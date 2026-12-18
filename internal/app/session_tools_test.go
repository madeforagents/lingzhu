package app

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/workspace/tool"
)

// sessionTestChats builds a caller, a same-workspace chat and a far-away chat.
func sessionTestChats(t *testing.T, a *App) (caller, other, far *agent.Conversation) {
	t.Helper()
	dirA := t.TempDir()
	dirB := t.TempDir()
	now := time.Now()
	caller = agent.NewConversation(1)
	caller.SessionID = "ses-caller"
	caller.Workspace = dirA
	caller.Title = "Caller chat"
	caller.UpdatedAt = now
	caller.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "fix the auth bug"},
		{ID: 2, Role: agent.RoleAssistant, Text: "found it in login"},
		{ID: 3, Role: agent.RoleUser, Text: "now add tests"},
		{ID: 4, Role: agent.RoleAssistant, Text: "tests pass"},
		{ID: 5, Role: agent.RoleUser, Text: "ship it"},
	}
	other = agent.NewConversation(2)
	other.SessionID = "ses-other"
	other.Workspace = dirA
	other.Title = "Other chat"
	other.UpdatedAt = now.Add(-time.Hour)
	other.Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Text: "unrelated topic"}}
	far = agent.NewConversation(3)
	far.SessionID = "ses-far"
	far.Workspace = dirB
	far.Title = "Far chat"
	far.UpdatedAt = now.Add(-2 * time.Hour)
	a.chats = []*agent.Conversation{caller, other, far}
	return caller, other, far
}

func TestSessionRenameAndMove(t *testing.T) {
	a := newTestApp(t)
	caller, other, _ := sessionTestChats(t, a)
	handler := a.sessionToolsHandler(caller)
	ctx := context.Background()

	text, err := handler(ctx, tool.SessionRequest{Op: "rename", Title: "  New   Name "})
	if err != nil {
		t.Fatal(err)
	}
	if caller.Title != "New Name" || !caller.TitleCustom || !strings.Contains(text, "ses-caller") {
		t.Errorf("rename caller: %q title %q custom %v", text, caller.Title, caller.TitleCustom)
	}
	text, err = handler(ctx, tool.SessionRequest{Op: "rename", SessionID: "ses-other", Title: "Other renamed"})
	if err != nil {
		t.Fatal(err)
	}
	if other.Title != "Other renamed" {
		t.Errorf("rename other: %q title %q", text, other.Title)
	}
	if _, err := handler(ctx, tool.SessionRequest{Op: "rename", SessionID: "ses-nope", Title: "x"}); err == nil {
		t.Error("rename of unknown session accepted")
	}

	target := t.TempDir()
	text, err = handler(ctx, tool.SessionRequest{Op: "move", Directory: target})
	if err != nil {
		t.Fatal(err)
	}
	if caller.Workspace != target || !strings.Contains(text, "next turn") {
		t.Errorf("move caller: %q workspace %q", text, caller.Workspace)
	}
	if _, err := handler(ctx, tool.SessionRequest{Op: "move", SessionID: "ses-other", Directory: target + "-missing"}); err == nil {
		t.Error("move to a missing directory accepted")
	}
	aFile := target + "-file"
	if err := os.WriteFile(aFile, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := handler(ctx, tool.SessionRequest{Op: "move", SessionID: "ses-other", Directory: aFile}); err == nil {
		t.Error("move to a file accepted")
	}
}

func TestSessionSearch(t *testing.T) {
	a := newTestApp(t)
	caller, _, _ := sessionTestChats(t, a)
	handler := a.sessionToolsHandler(caller)
	ctx := context.Background()

	text, err := handler(ctx, tool.SessionRequest{Op: "search"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "ses-caller") || !strings.Contains(text, "ses-other") || strings.Contains(text, "ses-far") {
		t.Errorf("project listing %q", text)
	}
	text, err = handler(ctx, tool.SessionRequest{Op: "search", Scope: "all"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "ses-far") {
		t.Errorf("all listing %q", text)
	}
	text, err = handler(ctx, tool.SessionRequest{Op: "search", Query: "auth bug"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "ses-caller") || strings.Contains(text, "ses-other") {
		t.Errorf("query search %q", text)
	}
	text, err = handler(ctx, tool.SessionRequest{Op: "search", SessionID: "ses-caller", Query: "auth"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "msg 1") || strings.Contains(text, "msg 3") {
		t.Errorf("inside search %q", text)
	}
}

func TestSessionRead(t *testing.T) {
	a := newTestApp(t)
	caller, _, _ := sessionTestChats(t, a)
	handler := a.sessionToolsHandler(caller)
	ctx := context.Background()
	read := func(req tool.SessionRequest) string {
		t.Helper()
		req.Op = "read"
		if req.SessionID == "" {
			req.SessionID = "ses-caller"
		}
		text, err := handler(ctx, req)
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	if text := read(tool.SessionRequest{Limit: 2}); !strings.Contains(text, "5 |") || !strings.Contains(text, "4 |") || strings.Contains(text, "3 |") {
		t.Errorf("newest %q", text)
	}
	if text := read(tool.SessionRequest{MessageID: 3, Direction: "before", Limit: 2}); !strings.Contains(text, "1 |") || strings.Contains(text, "3 |") {
		t.Errorf("before %q", text)
	}
	if text := read(tool.SessionRequest{MessageID: 3, Direction: "after", Limit: 2}); !strings.Contains(text, "5 |") || strings.Contains(text, "3 |") {
		t.Errorf("after %q", text)
	}
	if text := read(tool.SessionRequest{MessageID: 3, Direction: "after", Limit: 1}); !strings.Contains(text, "4 |") || strings.Contains(text, "5 |") {
		t.Errorf("after one %q", text)
	}
	if _, err := handler(ctx, tool.SessionRequest{Op: "read", SessionID: "ses-caller", MessageID: 99}); err == nil {
		t.Error("read with unknown anchor accepted")
	}
}

func TestSessionInterruptGuards(t *testing.T) {
	a := newTestApp(t)
	caller, _, _ := sessionTestChats(t, a)
	handler := a.sessionToolsHandler(caller)
	ctx := context.Background()

	if _, err := handler(ctx, tool.SessionRequest{Op: "interrupt", SessionID: "ses-caller"}); err == nil || !strings.Contains(err.Error(), "can't interrupt itself") {
		t.Errorf("self interrupt error %v", err)
	}
	text, err := handler(ctx, tool.SessionRequest{Op: "interrupt", SessionID: "ses-other"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "was not running") {
		t.Errorf("idle interrupt %q", text)
	}
	if _, err := handler(ctx, tool.SessionRequest{Op: "interrupt", SessionID: "ses-nope"}); err == nil {
		t.Error("interrupt of unknown session accepted")
	}
}

func TestModelsHandler(t *testing.T) {
	a := newTestApp(t)
	caller := agent.NewConversation(1)
	caller.SessionID = "ses-caller"
	caller.ModelProvider = "deepseek"
	caller.ModelID = "deepseek-chat"
	a.providers = []provider.Config{
		{ID: "openai", Name: "OpenAI", Models: []provider.Model{
			{ID: "gpt-x", Name: "GPT X"},
			{ID: "gpt-off", Name: "GPT Off", Disabled: true},
		}},
		{ID: "deepseek", Name: "DeepSeek", Models: []provider.Model{
			{ID: "deepseek-chat", Name: "DeepSeek Chat"},
		}},
	}
	handler := a.modelsHandler(caller)
	text, err := handler(context.Background(), tool.ModelsRequest{})
	if err != nil {
		t.Fatal(err)
	}
	own := strings.Index(text, "deepseek/deepseek-chat")
	other := strings.Index(text, "openai/gpt-x")
	if own < 0 || other < 0 || own > other {
		t.Errorf("own provider not first %q", text)
	}
	if strings.Contains(text, "gpt-off") {
		t.Errorf("disabled model listed %q", text)
	}
	text, err = handler(context.Background(), tool.ModelsRequest{Query: "gpt x"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "openai/gpt-x") || strings.Contains(text, "deepseek") {
		t.Errorf("query filter %q", text)
	}
}
