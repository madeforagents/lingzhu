package app

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"
)

// Undoing restores changed files, removes created ones, truncates the history, and returns the prompt to the composer.
func TestUndoFromRestoresFiles(t *testing.T) {
	a := newTestApp(t)
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	conv := a.current()
	dir := t.TempDir()
	conv.Workspace = dir
	changed := filepath.Join(dir, "a.txt")
	created := filepath.Join(dir, "b.txt")
	if err := os.WriteFile(changed, []byte("after"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(created, []byte("new file"), 0o644); err != nil {
		t.Fatal(err)
	}
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "make the changes", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "edit", ToolCallID: "call1"},
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "write", ToolCallID: "call2"},
		}},
	}
	conv.Summary = "earlier"
	conv.SummaryCutoff = 2
	a.saveChats()
	if err := a.store.SaveFileBackup(conv.ID, "call1", changed, true, 0o600, "before"); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveFileBackup(conv.ID, "call2", created, false, 0, ""); err != nil {
		t.Fatal(err)
	}

	a.undoFrom(conv.ID, 2)

	data, err := os.ReadFile(changed)
	if err != nil || string(data) != "before" {
		t.Errorf("changed file %q err %v", data, err)
	}
	if info, err := os.Stat(changed); err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Errorf("restored mode %v err %v", info, err)
	}
	if _, err := os.Stat(created); !os.IsNotExist(err) {
		t.Errorf("created file still exists, err %v", err)
	}
	if len(conv.Messages) != 1 || conv.Messages[0].Text != "make the changes" {
		t.Errorf("messages after undo %+v", conv.Messages)
	}
	if conv.Draft != "make the changes" || a.view.draftFor(conv).Peek() != "make the changes" {
		t.Errorf("draft %q signal %q", conv.Draft, a.view.draftFor(conv).Peek())
	}
	if conv.Summary != "" {
		t.Errorf("summary kept past undo: %q", conv.Summary)
	}
	left, err := a.store.LoadFileBackups(conv.ID, []string{"call1", "call2"})
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 0 {
		t.Errorf("backups left %+v", left)
	}
}

// Undo refuses to remove a changed call whose file backup is gone, rather than leaving the file changed.
func TestUndoWithoutBackupRefuses(t *testing.T) {
	a := newTestApp(t)
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	conv := a.current()
	conv.Messages = []*agent.Message{
		{ID: 1, Role: agent.RoleUser, Text: "change it", Done: true},
		{ID: 2, Role: agent.RoleAssistant, Done: true, Parts: []agent.Part{
			{Type: agent.PartTool, Status: agent.PartDone, Tool: "edit", ToolCallID: "call1"},
		}},
	}
	a.saveChats()
	a.undoFrom(conv.ID, 2)
	if len(conv.Messages) != 2 {
		t.Errorf("messages after refused undo %+v", conv.Messages)
	}
	if !strings.Contains(a.chatErr, a.text.ErrUndoBackupsMissing()) {
		t.Errorf("error %q", a.chatErr)
	}
}
