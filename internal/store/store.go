// Package store keeps the app's conversations and model settings in a
// local SQLite database.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/settings"

	_ "modernc.org/sqlite"
)

const (
	fileName     = "lingzhu.db"
	chatsFile    = "conversations.json"
	settingsFile = "settings.json"
)

// Store is the app's SQLite database.
type Store struct {
	db *sql.DB
}

// Chats is the conversations and the one the sidebar chose.
type Chats struct {
	Selected      uint64
	Conversations []*agent.Conversation
}

// Open opens the database in dir, creating it and its tables, and imports
// the JSON files earlier versions wrote when the database is empty.
func Open(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("store: no app data directory")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", filepath.Join(dir, fileName))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	s := &Store{db: db}
	if err := s.init(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.migrateJSON(dir); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// init turns on the pragmas the app wants and creates the schema.
func (s *Store) init() error {
	if _, err := s.db.Exec("PRAGMA busy_timeout = 5000"); err != nil {
		return fmt.Errorf("store: busy timeout: %w", err)
	}
	var mode string
	if err := s.db.QueryRow("PRAGMA journal_mode = WAL").Scan(&mode); err != nil {
		return fmt.Errorf("store: journal mode: %w", err)
	}
	if _, err := s.db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return fmt.Errorf("store: foreign keys: %w", err)
	}
	for _, statement := range schema {
		if _, err := s.db.Exec(statement); err != nil {
			return fmt.Errorf("store: schema: %w", err)
		}
	}
	if _, err := s.db.Exec("PRAGMA user_version = 1"); err != nil {
		return fmt.Errorf("store: schema version: %w", err)
	}
	return nil
}

var schema = []string{
	`CREATE TABLE IF NOT EXISTS conversations (
		id INTEGER PRIMARY KEY,
		position INTEGER NOT NULL,
		title TEXT NOT NULL DEFAULT '',
		draft TEXT NOT NULL DEFAULT '',
		updated_at INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS messages (
		conversation_id INTEGER NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
		id INTEGER NOT NULL,
		position INTEGER NOT NULL,
		role INTEGER NOT NULL,
		text TEXT NOT NULL DEFAULT '',
		done INTEGER NOT NULL DEFAULT 0,
		err_text TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (conversation_id, id)
	)`,
	`CREATE INDEX IF NOT EXISTS messages_order ON messages(conversation_id, position)`,
	`CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS app_state (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// LoadChats reads the conversations in sidebar order, their messages, and
// the chosen conversation. A reply that was streaming when the app quit
// comes back whole, and one that never got text goes.
func (s *Store) LoadChats() (Chats, error) {
	rows, err := s.db.Query("SELECT id, title, draft, updated_at FROM conversations ORDER BY position")
	if err != nil {
		return Chats{}, err
	}
	var out Chats
	byID := map[uint64]*agent.Conversation{}
	for rows.Next() {
		var (
			id      uint64
			title   string
			draft   string
			updated int64
		)
		if err := rows.Scan(&id, &title, &draft, &updated); err != nil {
			rows.Close()
			return Chats{}, err
		}
		conv := &agent.Conversation{ID: id, Title: title, Draft: draft, UpdatedAt: timeFromUnix(updated)}
		out.Conversations = append(out.Conversations, conv)
		byID[id] = conv
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Chats{}, err
	}
	rows.Close()

	messages, err := s.db.Query("SELECT conversation_id, id, role, text, done, err_text FROM messages ORDER BY conversation_id, position")
	if err != nil {
		return Chats{}, err
	}
	for messages.Next() {
		var (
			convID uint64
			id     uint64
			role   int
			text   string
			done   int
			errMsg string
		)
		if err := messages.Scan(&convID, &id, &role, &text, &done, &errMsg); err != nil {
			messages.Close()
			return Chats{}, err
		}
		conv := byID[convID]
		if conv == nil {
			continue
		}
		conv.Messages = append(conv.Messages, &agent.Message{
			ID:   id,
			Role: agent.Role(role),
			Text: text,
			Done: done != 0,
			Err:  errMsg,
		})
	}
	if err := messages.Err(); err != nil {
		messages.Close()
		return Chats{}, err
	}
	messages.Close()

	var selected string
	err = s.db.QueryRow("SELECT value FROM app_state WHERE key = 'selected'").Scan(&selected)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return Chats{}, err
	default:
		out.Selected, _ = strconv.ParseUint(selected, 10, 64)
	}
	for _, conv := range out.Conversations {
		normalize(conv)
	}
	return out, nil
}

// SaveChats writes the conversations and the chosen one, replacing what was
// there.
func (s *Store) SaveChats(state Chats) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM messages"); err != nil {
		return err
	}
	if _, err := tx.Exec("DELETE FROM conversations"); err != nil {
		return err
	}
	for pos, conv := range state.Conversations {
		if _, err := tx.Exec(
			"INSERT INTO conversations (id, position, title, draft, updated_at) VALUES (?, ?, ?, ?, ?)",
			conv.ID, pos, conv.Title, conv.Draft, unixNano(conv.UpdatedAt),
		); err != nil {
			return err
		}
		for mpos, m := range conv.Messages {
			if _, err := tx.Exec(
				"INSERT INTO messages (conversation_id, id, position, role, text, done, err_text) VALUES (?, ?, ?, ?, ?, ?, ?)",
				conv.ID, m.ID, mpos, int(m.Role), m.Text, m.Done, m.Err,
			); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(
		"INSERT INTO app_state (key, value) VALUES ('selected', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		strconv.FormatUint(state.Selected, 10),
	); err != nil {
		return err
	}
	return tx.Commit()
}

// LoadSettings reads the model settings.
func (s *Store) LoadSettings() (settings.Settings, error) {
	rows, err := s.db.Query("SELECT key, value FROM settings")
	if err != nil {
		return settings.Settings{}, err
	}
	defer rows.Close()
	var out settings.Settings
	for rows.Next() {
		var key, value string
		if err := rows.Scan(&key, &value); err != nil {
			return settings.Settings{}, err
		}
		switch key {
		case "base_url":
			out.BaseURL = value
		case "model":
			out.Model = value
		}
	}
	return out, rows.Err()
}

// SaveSettings writes the model settings, replacing what was there.
func (s *Store) SaveSettings(next settings.Settings) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec("DELETE FROM settings"); err != nil {
		return err
	}
	if _, err := tx.Exec(
		"INSERT INTO settings (key, value) VALUES ('base_url', ?), ('model', ?)",
		next.BaseURL, next.Model,
	); err != nil {
		return err
	}
	return tx.Commit()
}

// legacyChats is the shape of conversations.json before the database.
type legacyChats struct {
	Selected      uint64               `json:"selected"`
	Conversations []legacyConversation `json:"conversations"`
}

type legacyConversation struct {
	ID        uint64          `json:"id"`
	Title     string          `json:"title"`
	Draft     string          `json:"draft"`
	Messages  []legacyMessage `json:"messages"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

type legacyMessage struct {
	ID   uint64     `json:"id"`
	Role agent.Role `json:"role"`
	Text string     `json:"text"`
	Done bool       `json:"done"`
	Err  string     `json:"err"`
}

// legacySettings is the shape of settings.json before the database.
type legacySettings struct {
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
}

// chats converts the JSON conversations to what the app uses.
func (old legacyChats) chats() Chats {
	out := Chats{Selected: old.Selected}
	for _, c := range old.Conversations {
		conv := &agent.Conversation{
			ID:        c.ID,
			Title:     c.Title,
			Draft:     c.Draft,
			UpdatedAt: c.UpdatedAt,
		}
		for _, m := range c.Messages {
			conv.Messages = append(conv.Messages, &agent.Message{
				ID:   m.ID,
				Role: m.Role,
				Text: m.Text,
				Done: m.Done,
				Err:  m.Err,
			})
		}
		normalize(conv)
		out.Conversations = append(out.Conversations, conv)
	}
	return out
}

// migrateJSON imports the files earlier versions wrote, once, when their
// tables are empty. The files stay as a backup.
func (s *Store) migrateJSON(dir string) error {
	empty, err := s.empty("conversations")
	if err != nil {
		return err
	}
	if empty {
		data, err := os.ReadFile(filepath.Join(dir, chatsFile))
		switch {
		case err == nil:
			var old legacyChats
			if err := json.Unmarshal(data, &old); err != nil {
				return fmt.Errorf("store: read %s: %w", chatsFile, err)
			}
			if len(old.Conversations) > 0 {
				if err := s.SaveChats(old.chats()); err != nil {
					return err
				}
			}
		case !errors.Is(err, os.ErrNotExist):
			return err
		}
	}
	empty, err = s.empty("settings")
	if err != nil {
		return err
	}
	if empty {
		data, err := os.ReadFile(filepath.Join(dir, settingsFile))
		switch {
		case err == nil:
			var old legacySettings
			if err := json.Unmarshal(data, &old); err != nil {
				return fmt.Errorf("store: read %s: %w", settingsFile, err)
			}
			if err := s.SaveSettings(settings.Settings{BaseURL: old.BaseURL, Model: old.Model}); err != nil {
				return err
			}
		case !errors.Is(err, os.ErrNotExist):
			return err
		}
	}
	return nil
}

// empty reports whether table has no rows.
func (s *Store) empty(table string) (bool, error) {
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
		return false, err
	}
	return count == 0, nil
}

// normalize makes a loaded reply whole and drops one that never got text.
func normalize(conv *agent.Conversation) {
	for _, m := range conv.Messages {
		m.Done = true
	}
	if n := len(conv.Messages); n > 0 {
		last := conv.Messages[n-1]
		if last.Role == agent.RoleAssistant && last.Text == "" && last.Err == "" {
			conv.Messages = conv.Messages[:n-1]
		}
	}
}

// unixNano stores a time, zero for the zero time.
func unixNano(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixNano()
}

// timeFromUnix reads a time stored by unixNano.
func timeFromUnix(n int64) time.Time {
	if n == 0 {
		return time.Time{}
	}
	return time.Unix(0, n)
}
