package app

import (
	"os"
	"path/filepath"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/storage/store"
)

// undoFrom restores every file the conversation changed from the chosen message on, drops that part of the history, and puts the prompt that led there back in the composer.
func (a *App) undoFrom(convID, messageID uint64) {
	conv := a.conversation(convID)
	if conv == nil || conv.Busy() {
		return
	}
	idx := -1
	for i, m := range conv.Messages {
		if m.ID == messageID {
			idx = i
			break
		}
	}
	if idx < 0 {
		return
	}
	a.flushPersist()
	removedFirstID := conv.Messages[idx].ID
	var callIDs []string
	changed := map[string]bool{}
	for _, m := range conv.Messages[idx:] {
		for _, part := range m.Parts {
			if part.Type != agent.PartTool || part.ToolCallID == "" {
				continue
			}
			callIDs = append(callIDs, part.ToolCallID)
			if part.Status == agent.PartDone && (part.Tool == "edit" || part.Tool == "write" || part.Tool == "patch") {
				changed[part.ToolCallID] = true
			}
		}
	}
	var backups []store.FileBackup
	var restoreErr error
	if a.store != nil && len(callIDs) > 0 {
		loaded, err := a.store.LoadFileBackups(conv.ID, callIDs)
		if err != nil {
			a.chatErr = a.text.ErrUndo() + err.Error()
			a.touchScopes(scopeConversation | scopeSidebar)
			return
		}
		backups = loaded
		have := make(map[string]bool, len(backups))
		for _, backup := range backups {
			have[backup.ToolCallID] = true
		}
		for callID := range changed {
			if !have[callID] {
				a.chatErr = a.text.ErrUndo() + a.text.ErrUndoBackupsMissing()
				a.touchScopes(scopeConversation | scopeSidebar)
				return
			}
		}
		for _, backup := range backups {
			if err := restoreBackup(backup.Path, backup.Existed, backup.Mode, backup.Body); err != nil && restoreErr == nil {
				restoreErr = err
			}
		}
		if restoreErr == nil {
			if err := a.store.DeleteFileBackups(conv.ID, callIDs); err != nil {
				restoreErr = err
			}
		}
	}
	prompt := ""
	for i := idx - 1; i >= 0; i-- {
		if conv.Messages[i].Role == agent.RoleUser {
			prompt = conv.Messages[i].Text
			break
		}
	}
	conv.Messages = conv.Messages[:idx]
	if conv.SummaryCutoff >= removedFirstID {
		conv.Summary = ""
		conv.SummaryCutoff = 0
	}
	conv.Queued = nil
	a.queues.Clear(conv.ID)
	a.setDraft(conv, prompt)
	conv.UpdatedAt = time.Now()
	a.forgetChatView(conv.ID)
	a.saveChats()
	a.deleteMessagesFrom(conv.ID, removedFirstID)
	if restoreErr != nil {
		a.chatErr = a.text.ErrUndo() + restoreErr.Error()
	}
	a.touchScopes(scopeConversation | scopeSidebar)
}

// restoreBackup puts one file back to its backed-up content and mode, removing it when the call created it.
func restoreBackup(path string, existed bool, mode os.FileMode, body string) error {
	if !existed {
		if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	perm := mode.Perm()
	if perm == 0 {
		perm = 0o644
	}
	if err := os.WriteFile(path, []byte(body), perm); err != nil {
		return err
	}
	return os.Chmod(path, perm)
}
