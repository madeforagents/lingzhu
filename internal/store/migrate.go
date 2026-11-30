package store

import (
	"encoding/json"
	"strings"

	"lingzhu/internal/agent"
	"lingzhu/internal/provider"
)

// migrateV2 adds the columns and tables version 1 did not have, and makes
// the old single provider a custom provider.
func (s *Store) migrateV2() error {
	columns := []struct {
		table, definition string
	}{
		{"conversations", "model_provider TEXT NOT NULL DEFAULT ''"},
		{"conversations", "model_id TEXT NOT NULL DEFAULT ''"},
		{"conversations", "session_id TEXT NOT NULL DEFAULT ''"},
		{"conversations", "workspace TEXT NOT NULL DEFAULT ''"},
		{"messages", "parts_json TEXT NOT NULL DEFAULT '[]'"},
		{"messages", "status TEXT NOT NULL DEFAULT ''"},
		{"messages", "usage_json TEXT NOT NULL DEFAULT ''"},
	}
	for _, column := range columns {
		if err := s.addColumn(column.table, column.definition); err != nil {
			return err
		}
	}
	if err := s.migrateLegacySettings(); err != nil {
		return err
	}
	if err := s.migrateSessionIDs(); err != nil {
		return err
	}
	return s.migrateMessageParts()
}

// addColumn adds a column, ignoring one a partial migration already added.
func (s *Store) addColumn(table, definition string) error {
	_, err := s.db.Exec("ALTER TABLE " + table + " ADD COLUMN " + definition)
	if err != nil && strings.Contains(err.Error(), "duplicate column name") {
		return nil
	}
	return err
}

// migrateLegacySettings turns version 1's single model endpoint into a
// custom provider.
func (s *Store) migrateLegacySettings() error {
	var base, model string
	rows, err := s.db.Query("SELECT key, value FROM settings")
	if err != nil {
		return err
	}
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			rows.Close()
			return err
		}
		switch key {
		case "base_url":
			base = value
		case "model":
			model = value
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if base == "" || model == "" {
		return nil
	}
	cfg := legacyConfig(base, model)
	if err := s.SaveProvider(cfg); err != nil {
		return err
	}
	return nil
}

// migrateSessionIDs gives conversations from before sessions existed a
// stable id.
func (s *Store) migrateSessionIDs() error {
	rows, err := s.db.Query("SELECT id FROM conversations WHERE session_id = ''")
	if err != nil {
		return err
	}
	var ids []uint64
	for rows.Next() {
		var id uint64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range ids {
		if _, err := s.db.Exec("UPDATE conversations SET session_id = ? WHERE id = ?", agent.NewSessionID(), id); err != nil {
			return err
		}
	}
	return nil
}

// storedPart is the shape of a message part in parts_json.
type storedPart struct {
	Type string `json:"type"`
	Text string `json:"text,omitempty"`
}

// migrateMessageParts writes the old flat text into parts_json.
func (s *Store) migrateMessageParts() error {
	rows, err := s.db.Query("SELECT conversation_id, id, text FROM messages WHERE parts_json = '' OR parts_json = '[]'")
	if err != nil {
		return err
	}
	type message struct {
		conv uint64
		id   uint64
		text string
	}
	var messages []message
	for rows.Next() {
		var m message
		if err := rows.Scan(&m.conv, &m.id, &m.text); err != nil {
			rows.Close()
			return err
		}
		messages = append(messages, m)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, m := range messages {
		parts := []storedPart{}
		if m.text != "" {
			parts = append(parts, storedPart{Type: agent.PartText, Text: m.text})
		}
		data, err := json.Marshal(parts)
		if err != nil {
			return err
		}
		if _, err := s.db.Exec(
			"UPDATE messages SET parts_json = ? WHERE conversation_id = ? AND id = ?",
			string(data), m.conv, m.id,
		); err != nil {
			return err
		}
	}
	return nil
}

// legacyConfig is the config made from version 1's base URL and model.
func legacyConfig(base, model string) provider.Config {
	return provider.Config{
		ID:         "custom",
		Preset:     provider.Custom,
		Name:       "OpenAI Compatible",
		BaseURL:    strings.TrimRight(strings.TrimSpace(base), "/"),
		ChatPath:   "/chat/completions",
		ModelsPath: "/models",
		Models:     []provider.Model{provider.NewModel(provider.Custom, model)},
	}
}
