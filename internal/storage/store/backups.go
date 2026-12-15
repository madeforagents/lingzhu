package store

import (
	"os"
	"strings"
	"time"
)

// FileBackup is one file's content and mode before a tool call changed it, kept so the change can be undone.
type FileBackup struct {
	ToolCallID string
	Path       string
	Existed    bool
	Mode       os.FileMode
	Body       string
}

// SaveFileBackup remembers one file's pre-change state for a tool call.
func (s *Store) SaveFileBackup(conversationID uint64, toolCallID, path string, existed bool, mode os.FileMode, body string) error {
	_, err := s.db.Exec(
		`INSERT INTO file_backups (conversation_id, tool_call_id, path, existed, mode, body, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		conversationID, toolCallID, path, boolInt(existed), int(mode.Perm()), body, time.Now().UnixNano(),
	)
	return err
}

// LoadFileBackups reads the backups for the given tool calls, newest first, so restoring in order replays history backwards.
func (s *Store) LoadFileBackups(conversationID uint64, toolCallIDs []string) ([]FileBackup, error) {
	if len(toolCallIDs) == 0 {
		return nil, nil
	}
	placeholders := make([]string, len(toolCallIDs))
	args := make([]any, 0, len(toolCallIDs)+1)
	args = append(args, conversationID)
	for i, id := range toolCallIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	query := `SELECT tool_call_id, path, existed, mode, body FROM file_backups
		WHERE conversation_id = ? AND tool_call_id IN (` + strings.Join(placeholders, ",") + `) ORDER BY id DESC`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []FileBackup
	for rows.Next() {
		var backup FileBackup
		var existed, mode int
		if err := rows.Scan(&backup.ToolCallID, &backup.Path, &existed, &mode, &backup.Body); err != nil {
			return nil, err
		}
		backup.Existed = existed != 0
		backup.Mode = os.FileMode(mode).Perm()
		out = append(out, backup)
	}
	return out, rows.Err()
}

// CleanupFileBackups removes file backups older than cutoff, bounding how much old file content the database keeps.
func (s *Store) CleanupFileBackups(cutoff time.Time) error {
	_, err := s.db.Exec("DELETE FROM file_backups WHERE created_at < ?", cutoff.UnixNano())
	return err
}

// DeleteFileBackups drops the backups for the given tool calls, as after their changes were undone.
func (s *Store) DeleteFileBackups(conversationID uint64, toolCallIDs []string) error {
	if len(toolCallIDs) == 0 {
		return nil
	}
	placeholders := make([]string, len(toolCallIDs))
	args := make([]any, 0, len(toolCallIDs)+1)
	args = append(args, conversationID)
	for i, id := range toolCallIDs {
		placeholders[i] = "?"
		args = append(args, id)
	}
	query := `DELETE FROM file_backups WHERE conversation_id = ? AND tool_call_id IN (` + strings.Join(placeholders, ",") + `)`
	_, err := s.db.Exec(query, args...)
	return err
}
