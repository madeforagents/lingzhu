package store

import (
	"database/sql"
	"path/filepath"
	"testing"
)

// A database from when outputs were files keeps its jobs, its column renamed to hold the output's id.
func TestUpgradeRenamesOutputPath(t *testing.T) {
	dir := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(dir, "lingzhu.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE shell_jobs (
		id TEXT PRIMARY KEY,
		conversation_id INTEGER NOT NULL DEFAULT 0,
		command TEXT NOT NULL DEFAULT '',
		workdir TEXT NOT NULL DEFAULT '',
		output_path TEXT NOT NULL DEFAULT '',
		pid INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'running',
		exit_code INTEGER NOT NULL DEFAULT 0,
		error_text TEXT NOT NULL DEFAULT '',
		started_at INTEGER NOT NULL DEFAULT 0,
		completed_at INTEGER NOT NULL DEFAULT 0,
		notified INTEGER NOT NULL DEFAULT 0
	)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO shell_jobs (id, output_path) VALUES ('job_1', 'C:/logs/shell-1.log')`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	records, err := s.LoadJobs()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].OutputID != "C:/logs/shell-1.log" {
		t.Errorf("jobs %+v", records)
	}
}
