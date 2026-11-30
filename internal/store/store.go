// Package store keeps the app's conversations, provider settings and
// preferences in a local SQLite database.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"lingzhu/internal/agent"

	_ "modernc.org/sqlite"
)

const (
	fileName     = "lingzhu.db"
	chatsFile    = "conversations.json"
	settingsFile = "settings.json"

	schemaVersion = 8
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
	if version < 6 {
		for _, column := range []string{
			"queued_json TEXT NOT NULL DEFAULT '[]'",
			"summary TEXT NOT NULL DEFAULT ''",
			"summary_cutoff INTEGER NOT NULL DEFAULT 0",
		} {
			if err := s.addColumn("conversations", column); err != nil {
				return err
			}
		}
	}
	if version < 7 {
		if err := s.addColumn("conversations", "reasoning_effort TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	if version < 8 {
		if err := s.addColumn("conversations", "instructions_json TEXT NOT NULL DEFAULT ''"); err != nil {
			return err
		}
	}
	if _, err := s.db.Exec("PRAGMA user_version = " + strconv.Itoa(schemaVersion)); err != nil {
		return fmt.Errorf("store: schema version: %w", err)
	}
	return nil
}

// Close closes the database.
func (s *Store) Close() error {
	return s.db.Close()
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
