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

// upgrade renames the column an earlier build kept a full output's path in, so a database from when outputs were files keeps its jobs.
func (s *Store) upgrade() error {
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('shell_jobs') WHERE name = 'output_path'`).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	_, err := s.db.Exec(`ALTER TABLE shell_jobs RENAME COLUMN output_path TO output_id`)
	return err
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
