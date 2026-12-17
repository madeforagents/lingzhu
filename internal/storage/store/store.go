// Package store keeps the app's conversations, provider settings and preferences in a local SQLite database.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"lingzhu/internal/assistant/agent"

	_ "modernc.org/sqlite"
)

const (
	fileName = "lingzhu.db"

	// schemaVersion stays 0 while the app is unreleased: the schema is created whole, without migrations.
	schemaVersion = 0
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

// Open opens the database in dir, creating it and its tables. The app is unreleased, so the schema is created whole: only the one column upgrade in upgrade moves a database from when outputs were files.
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
	if err := s.init(); err != nil {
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
	if err := s.upgrade(); err != nil {
		return fmt.Errorf("store: upgrade: %w", err)
	}
	if _, err := s.db.Exec("PRAGMA user_version = " + strconv.Itoa(schemaVersion)); err != nil {
		return fmt.Errorf("store: schema version: %w", err)
	}
	return nil
}

// upgrade moves a database from an earlier build: it renames the column an earlier build kept a full output's path in, and adds the conversation columns newer builds read.
func (s *Store) upgrade() error {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('shell_jobs') WHERE name = 'output_path'`).Scan(&n); err != nil {
		return err
	}
	if n > 0 {
		if _, err := s.db.Exec(`ALTER TABLE shell_jobs RENAME COLUMN output_path TO output_id`); err != nil {
			return err
		}
	}
	for _, column := range []struct{ name, ddl string }{
		{"mode", `ALTER TABLE conversations ADD COLUMN mode TEXT NOT NULL DEFAULT ''`},
		{"title_custom", `ALTER TABLE conversations ADD COLUMN title_custom INTEGER NOT NULL DEFAULT 0`},
		{"instructions_base", `ALTER TABLE conversations ADD COLUMN instructions_base TEXT NOT NULL DEFAULT ''`},
		{"instructions_text", `ALTER TABLE conversations ADD COLUMN instructions_text TEXT NOT NULL DEFAULT ''`},
		{"skills_base", `ALTER TABLE conversations ADD COLUMN skills_base TEXT NOT NULL DEFAULT ''`},
		{"skills_text", `ALTER TABLE conversations ADD COLUMN skills_text TEXT NOT NULL DEFAULT ''`},
		{"native_window", `ALTER TABLE conversations ADD COLUMN native_window TEXT NOT NULL DEFAULT ''`},
		{"native_provider", `ALTER TABLE conversations ADD COLUMN native_provider TEXT NOT NULL DEFAULT ''`},
		{"native_model", `ALTER TABLE conversations ADD COLUMN native_model TEXT NOT NULL DEFAULT ''`},
		{"active_tools_json", `ALTER TABLE conversations ADD COLUMN active_tools_json TEXT NOT NULL DEFAULT '[]'`},
		{"tool_digests_json", `ALTER TABLE conversations ADD COLUMN tool_digests_json TEXT NOT NULL DEFAULT ''`},
	} {
		var have int
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('conversations') WHERE name = ?`, column.name).Scan(&have); err != nil {
			return err
		}
		if have == 0 {
			if _, err := s.db.Exec(column.ddl); err != nil {
				return err
			}
		}
	}
	var fileMode int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('file_backups') WHERE name = 'mode'`).Scan(&fileMode); err != nil {
		return err
	}
	if fileMode == 0 {
		if _, err := s.db.Exec(`ALTER TABLE file_backups ADD COLUMN mode INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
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
