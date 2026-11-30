// Package store keeps the app's conversations, provider settings and
// preferences in a local SQLite database.
package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/permission"
	"lingzhu/internal/provider"

	_ "modernc.org/sqlite"
)

const (
	fileName     = "lingzhu.db"
	chatsFile    = "conversations.json"
	settingsFile = "settings.json"

	schemaVersion = 5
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

// Open opens the database in dir, creating it, migrating older schemas and
// importing the JSON files earlier versions wrote when the database is
// empty.
func Open(dir string) (*Store, error) {
	if dir == "" {
		return nil, errors.New("store: no app data directory")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	path := filepath.Join(dir, fileName)
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	s := &Store{db: db}
	version, err := s.userVersion()
	if err != nil {
		db.Close()
		return nil, err
	}
	if version > 0 && version < schemaVersion {
		if err := backup(path); err != nil {
			db.Close()
			return nil, err
		}
	}
	if err := s.init(version); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.migrateJSON(dir); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// init turns on the pragmas the app wants, creates or upgrades the schema.
func (s *Store) init(version int) error {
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
	if version < 2 {
		if err := s.migrateV2(); err != nil {
			return err
		}
	}
	if version < 4 {
		if err := s.addColumn("conversations", "closed INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	if version < 5 {
		if err := s.addColumn("conversations", "temporary INTEGER NOT NULL DEFAULT 0"); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec("PRAGMA user_version = " + strconv.Itoa(schemaVersion)); err != nil {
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
		updated_at INTEGER NOT NULL DEFAULT 0,
		model_provider TEXT NOT NULL DEFAULT '',
		model_id TEXT NOT NULL DEFAULT '',
		session_id TEXT NOT NULL DEFAULT '',
		workspace TEXT NOT NULL DEFAULT '',
		closed INTEGER NOT NULL DEFAULT 0,
		temporary INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS messages (
		conversation_id INTEGER NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
		id INTEGER NOT NULL,
		position INTEGER NOT NULL,
		role INTEGER NOT NULL,
		text TEXT NOT NULL DEFAULT '',
		done INTEGER NOT NULL DEFAULT 0,
		err_text TEXT NOT NULL DEFAULT '',
		parts_json TEXT NOT NULL DEFAULT '[]',
		-- status and usage_json are left from earlier versions and are no
		-- longer read or written; drop them with the next schema change.
		status TEXT NOT NULL DEFAULT '',
		usage_json TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (conversation_id, id)
	)`,
	`CREATE INDEX IF NOT EXISTS messages_order ON messages(conversation_id, position)`,
	`CREATE TABLE IF NOT EXISTS provider_configs (
		id TEXT PRIMARY KEY,
		preset TEXT NOT NULL,
		name TEXT NOT NULL,
		base_url TEXT NOT NULL,
		chat_path TEXT NOT NULL DEFAULT '',
		models_path TEXT NOT NULL DEFAULT '',
		key_required INTEGER NOT NULL DEFAULT 0,
		models_json TEXT NOT NULL DEFAULT '[]',
		-- enabled and updated_at are left from earlier versions and are no
		-- longer read or written; drop them with the next schema change.
		enabled INTEGER NOT NULL DEFAULT 1,
		created_at INTEGER NOT NULL DEFAULT 0,
		updated_at INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS app_state (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS permission_rules (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		action TEXT NOT NULL,
		resource TEXT NOT NULL,
		created_at INTEGER NOT NULL DEFAULT 0,
		UNIQUE(action, resource)
	)`,
}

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
			parts = append(parts, storedPart{Type: "text", Text: m.text})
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

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// LoadChats reads the conversations in sidebar order, their messages, and
// the chosen conversation. A reply that was streaming when the app quit
// comes back whole, and one that never got text goes.
func (s *Store) LoadChats() (Chats, error) {
	rows, err := s.db.Query(`SELECT id, title, draft, updated_at,
		model_provider, model_id, session_id, workspace, closed, temporary
		FROM conversations ORDER BY position`)
	if err != nil {
		return Chats{}, err
	}
	var out Chats
	byID := map[uint64]*agent.Conversation{}
	for rows.Next() {
		var (
			id        uint64
			title     string
			draft     string
			updated   int64
			provider  string
			model     string
			sessionID string
			workspace string
			closed    int
			temporary int
		)
		if err := rows.Scan(&id, &title, &draft, &updated, &provider, &model, &sessionID, &workspace, &closed, &temporary); err != nil {
			rows.Close()
			return Chats{}, err
		}
		if sessionID == "" {
			sessionID = agent.NewSessionID()
		}
		conv := &agent.Conversation{
			ID:            id,
			Title:         title,
			Draft:         draft,
			UpdatedAt:     timeFromUnix(updated),
			ModelProvider: provider,
			ModelID:       model,
			SessionID:     sessionID,
			Workspace:     workspace,
			Closed:        closed != 0,
			Temporary:     temporary != 0,
		}
		out.Conversations = append(out.Conversations, conv)
		byID[id] = conv
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Chats{}, err
	}
	rows.Close()

	messages, err := s.db.Query(`SELECT conversation_id, id, role, text, done, err_text, parts_json
		FROM messages ORDER BY conversation_id, position`)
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
			parts  string
		)
		if err := messages.Scan(&convID, &id, &role, &text, &done, &errMsg, &parts); err != nil {
			messages.Close()
			return Chats{}, err
		}
		conv := byID[convID]
		if conv == nil {
			continue
		}
		message := &agent.Message{
			ID:    id,
			Role:  agent.Role(role),
			Text:  text,
			Done:  done != 0,
			Err:   errMsg,
			Parts: textParts(parts),
		}
		// Parts are the record; SyncParts fills Text and ToolCalls from them
		// and keeps the text an older row stored beside them.
		message.SyncParts()
		conv.Messages = append(conv.Messages, message)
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
		conv.Normalize()
	}
	return out, nil
}

// textParts reads a message's parts, keeping old rows readable.
func textParts(parts string) []agent.Part {
	if parts == "" || parts == "[]" {
		return nil
	}
	var stored []agent.Part
	if err := json.Unmarshal([]byte(parts), &stored); err != nil {
		return nil
	}
	return stored
}

// SaveChats writes the conversations and the chosen one. It updates what
// changed and removes what is gone, rather than replacing every row, so a
// long conversation is not rewritten each time a reply finishes.
func (s *Store) SaveChats(state Chats) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	live := make(map[uint64]*agent.Conversation, len(state.Conversations))
	for _, conv := range state.Conversations {
		live[conv.ID] = conv
	}
	if err := deleteGone(tx, live); err != nil {
		return err
	}
	for pos, conv := range state.Conversations {
		sessionID := conv.SessionID
		if sessionID == "" {
			sessionID = agent.NewSessionID()
			conv.SessionID = sessionID
		}
		if _, err := tx.Exec(
			`INSERT INTO conversations
			(id, position, title, draft, updated_at, model_provider, model_id, session_id, workspace, closed, temporary)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				position = excluded.position,
				title = excluded.title,
				draft = excluded.draft,
				updated_at = excluded.updated_at,
				model_provider = excluded.model_provider,
				model_id = excluded.model_id,
				session_id = excluded.session_id,
				workspace = excluded.workspace,
				closed = excluded.closed,
				temporary = excluded.temporary`,
			conv.ID, pos, conv.Title, conv.Draft, unixNano(conv.UpdatedAt),
			conv.ModelProvider, conv.ModelID, sessionID, conv.Workspace, boolInt(conv.Closed), boolInt(conv.Temporary),
		); err != nil {
			return err
		}
		for mpos, m := range conv.Messages {
			parts := m.Parts
			if len(parts) == 0 && m.Text != "" {
				parts = []agent.Part{{Type: agent.PartText, Text: m.Text}}
			}
			partsJSON, err := json.Marshal(parts)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(
				`INSERT INTO messages
				(conversation_id, id, position, role, text, done, err_text, parts_json)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)
				ON CONFLICT(conversation_id, id) DO UPDATE SET
					position = excluded.position,
					role = excluded.role,
					text = excluded.text,
					done = excluded.done,
					err_text = excluded.err_text,
					parts_json = excluded.parts_json`,
				conv.ID, m.ID, mpos, int(m.Role), m.Text, m.Done, m.Err, string(partsJSON),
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

// deleteGone removes the conversations and messages a save no longer holds,
// leaving the rows that are still there in place.
func deleteGone(tx *sql.Tx, live map[uint64]*agent.Conversation) error {
	rows, err := tx.Query("SELECT id FROM conversations")
	if err != nil {
		return err
	}
	var gone []uint64
	for rows.Next() {
		var id uint64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		if _, ok := live[id]; !ok {
			gone = append(gone, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range gone {
		if _, err := tx.Exec("DELETE FROM conversations WHERE id = ?", id); err != nil {
			return err
		}
	}

	rows, err = tx.Query("SELECT conversation_id, id FROM messages")
	if err != nil {
		return err
	}
	type key struct {
		conv, message uint64
	}
	var stale []key
	for rows.Next() {
		var k key
		if err := rows.Scan(&k.conv, &k.message); err != nil {
			rows.Close()
			return err
		}
		conv := live[k.conv]
		if conv == nil || !holdsMessage(conv, k.message) {
			stale = append(stale, k)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, k := range stale {
		if _, err := tx.Exec("DELETE FROM messages WHERE conversation_id = ? AND id = ?", k.conv, k.message); err != nil {
			return err
		}
	}
	return nil
}

// holdsMessage reports whether conv still has a message with id.
func holdsMessage(conv *agent.Conversation, id uint64) bool {
	for _, m := range conv.Messages {
		if m.ID == id {
			return true
		}
	}
	return false
}

// SaveDraftText writes a conversation's composer text as it changes. A
// draft first typed in becomes a temporary conversation, so it comes back at
// the next launch; the first send promotes it to a saved session.
func (s *Store) SaveDraftText(conv *agent.Conversation, position int) error {
	sessionID := conv.SessionID
	if sessionID == "" {
		sessionID = agent.NewSessionID()
		conv.SessionID = sessionID
	}
	_, err := s.db.Exec(
		`INSERT INTO conversations
		(id, position, title, draft, updated_at, model_provider, model_id, session_id, workspace, closed, temporary)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET draft = excluded.draft`,
		conv.ID, position, conv.Title, conv.Draft, unixNano(conv.UpdatedAt),
		conv.ModelProvider, conv.ModelID, sessionID, conv.Workspace, boolInt(conv.Closed), boolInt(conv.Temporary),
	)
	return err
}

// SaveSelected writes the conversation the sidebar chose.
func (s *Store) SaveSelected(id uint64) error {
	_, err := s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES ('selected', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		strconv.FormatUint(id, 10),
	)
	return err
}

// LoadLastModel reads the model the user chose last, which conversations
// without one start from.
func (s *Store) LoadLastModel() (provider.Ref, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM app_state WHERE key = 'last_model'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return provider.Ref{}, nil
	}
	if err != nil {
		return provider.Ref{}, err
	}
	var ref provider.Ref
	if err := json.Unmarshal([]byte(value), &ref); err != nil {
		return provider.Ref{}, err
	}
	return ref, nil
}

// SaveLastModel writes the model the user chose last.
func (s *Store) SaveLastModel(ref provider.Ref) error {
	data, err := json.Marshal(ref)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES ('last_model', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		string(data),
	)
	return err
}

// LoadRecentWorkspaces reads the folders the user chose lately, newest
// first.
func (s *Store) LoadRecentWorkspaces() ([]string, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM app_state WHERE key = 'recent_workspaces'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	if err := json.Unmarshal([]byte(value), &paths); err != nil {
		return nil, err
	}
	return paths, nil
}

// SaveRecentWorkspaces writes the folders the user chose lately, newest
// first.
func (s *Store) SaveRecentWorkspaces(paths []string) error {
	data, err := json.Marshal(paths)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES ('recent_workspaces', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		string(data),
	)
	return err
}

// LoadProviders reads the configured providers.
func (s *Store) LoadProviders() ([]provider.Config, error) {
	rows, err := s.db.Query(`SELECT id, preset, name, base_url, chat_path, models_path,
		key_required, models_json FROM provider_configs ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []provider.Config
	for rows.Next() {
		var (
			cfg       provider.Config
			preset    string
			keyNeeded int
			models    string
		)
		if err := rows.Scan(&cfg.ID, &preset, &cfg.Name, &cfg.BaseURL,
			&cfg.ChatPath, &cfg.ModelsPath, &keyNeeded, &models); err != nil {
			return nil, err
		}
		cfg.Preset = provider.PresetID(preset)
		cfg.KeyRequired = keyNeeded != 0
		if models != "" {
			if err := json.Unmarshal([]byte(models), &cfg.Models); err != nil {
				cfg.Models = nil
			}
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

// SaveProvider adds or updates a provider.
func (s *Store) SaveProvider(cfg provider.Config) error {
	models, err := json.Marshal(cfg.Models)
	if err != nil {
		return err
	}
	now := time.Now().UnixNano()
	_, err = s.db.Exec(
		`INSERT INTO provider_configs
		(id, preset, name, base_url, chat_path, models_path, key_required, models_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			preset = excluded.preset,
			name = excluded.name,
			base_url = excluded.base_url,
			chat_path = excluded.chat_path,
			models_path = excluded.models_path,
			key_required = excluded.key_required,
			models_json = excluded.models_json`,
		cfg.ID, string(cfg.Preset), cfg.Name, cfg.BaseURL, cfg.ChatPath, cfg.ModelsPath,
		boolInt(cfg.KeyRequired), string(models), now,
	)
	return err
}

// DeleteProvider removes a provider.
func (s *Store) DeleteProvider(id string) error {
	_, err := s.db.Exec("DELETE FROM provider_configs WHERE id = ?", id)
	return err
}

// LoadPermissionRules reads the approvals the user chose to remember.
func (s *Store) LoadPermissionRules() ([]permission.Rule, error) {
	rows, err := s.db.Query("SELECT action, resource FROM permission_rules ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []permission.Rule
	for rows.Next() {
		var rule permission.Rule
		if err := rows.Scan(&rule.Action, &rule.Resource); err != nil {
			return nil, err
		}
		rule.Effect = permission.Allow
		out = append(out, rule)
	}
	return out, rows.Err()
}

// SavePermissionRule remembers one approval.
func (s *Store) SavePermissionRule(rule permission.Rule) error {
	if rule.Action == "" || rule.Resource == "" {
		return nil
	}
	_, err := s.db.Exec(
		`INSERT INTO permission_rules (action, resource, created_at) VALUES (?, ?, ?)
		 ON CONFLICT(action, resource) DO NOTHING`,
		rule.Action, rule.Resource, time.Now().UnixNano(),
	)
	return err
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
	empty, err = s.empty("provider_configs")
	if err != nil {
		return err
	}
	if !empty {
		return nil
	}
	if err := s.migrateLegacySettings(); err != nil {
		return err
	}
	empty, err = s.empty("provider_configs")
	if err != nil {
		return err
	}
	if !empty {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(dir, settingsFile))
	switch {
	case err == nil:
		var old legacySettings
		if err := json.Unmarshal(data, &old); err != nil {
			return fmt.Errorf("store: read %s: %w", settingsFile, err)
		}
		if old.BaseURL == "" || old.Model == "" {
			return nil
		}
		cfg := legacyConfig(old.BaseURL, old.Model)
		if err := s.SaveProvider(cfg); err != nil {
			return err
		}
		return nil
	case errors.Is(err, os.ErrNotExist):
		return nil
	default:
		return err
	}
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
			SessionID: agent.NewSessionID(),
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
		conv.Normalize()
		out.Conversations = append(out.Conversations, conv)
	}
	return out
}

// empty reports whether table has no rows.
func (s *Store) empty(table string) (bool, error) {
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
		return false, err
	}
	return count == 0, nil
}

// userVersion reads the schema version.
func (s *Store) userVersion() (int, error) {
	var version int
	if err := s.db.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return 0, err
	}
	return version, nil
}

// backup copies a database from before the schema migration, with its WAL
// files, once.
func backup(path string) error {
	dst := path + ".v1.bak"
	if _, err := os.Stat(dst); err == nil {
		return nil
	}
	if err := copyFile(path, dst); err != nil {
		return fmt.Errorf("store: backup: %w", err)
	}
	for _, suffix := range []string{"-wal", "-shm"} {
		if err := copyFile(path+suffix, dst+suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("store: backup: %w", err)
		}
	}
	return nil
}

// copyFile copies src to dst.
func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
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
