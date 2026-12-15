package tool

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

// Changing tools report each file's prior content to the backup handler under their call id.
func TestBackupCaptured(t *testing.T) {
	env := testEnv(t)
	type saved struct {
		convID uint64
		callID string
		path   string
		exists bool
		mode   os.FileMode
		body   string
	}
	var saves []saved
	runtime := NewRuntime(env.Workspace, env.SessionID, func(context.Context, permission.Request) error { return nil })
	runtime.env.ConversationID = 42
	runtime.SetBackupHandler(func(convID uint64, callID, path string, existed bool, mode os.FileMode, body string) error {
		saves = append(saves, saved{convID, callID, path, existed, mode, body})
		return nil
	})
	if _, err := runtime.Execute(context.Background(), agent.ToolCall{
		Name: "edit", ID: "call_edit",
		Arguments: `{"path":"pkg/util.go","oldString":"a + b","newString":"a+b"}`,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Execute(context.Background(), agent.ToolCall{
		Name: "write", ID: "call_write",
		Arguments: `{"path":"fresh.txt","content":"hello"}`,
	}); err != nil {
		t.Fatal(err)
	}
	if len(saves) != 2 {
		t.Fatalf("saves %+v", saves)
	}
	if saves[0].convID != 42 || saves[0].callID != "call_edit" || !saves[0].exists || saves[0].path != filepath.Join(env.Workspace, "pkg", "util.go") {
		t.Errorf("edit save %+v", saves[0])
	}
	if saves[0].mode == 0 {
		t.Errorf("edit save lost the file mode: %+v", saves[0])
	}
	if saves[1].callID != "call_write" || saves[1].exists || saves[1].mode == 0 {
		t.Errorf("write save %+v", saves[1])
	}
	if _, err := os.Stat(filepath.Join(env.Workspace, "fresh.txt")); err != nil {
		t.Error(err)
	}
}
