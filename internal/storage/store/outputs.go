package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"
)

// SaveOutput keeps text under a new id, which a call's full output is named by instead of a file.
func (s *Store) SaveOutput(text string) (string, error) {
	id, err := outputID()
	if err != nil {
		return "", err
	}
	_, err = s.db.Exec("INSERT INTO outputs (id, created_at, body) VALUES (?, ?, ?)", id, time.Now().UnixMilli(), text)
	if err != nil {
		return "", err
	}
	return id, nil
}

// LoadOutput reads the text kept under id.
func (s *Store) LoadOutput(id string) (string, bool, error) {
	var body string
	err := s.db.QueryRow("SELECT body FROM outputs WHERE id = ?", id).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return body, true, nil
}

// CleanupOutputs removes the outputs saved before cutoff.
func (s *Store) CleanupOutputs(cutoff time.Time) error {
	_, err := s.db.Exec("DELETE FROM outputs WHERE created_at < ?", cutoff.UnixMilli())
	return err
}

// CleanupUnusedOutputs removes old outputs that no stored message or shell job references.
func (s *Store) CleanupUnusedOutputs(cutoff time.Time) error {
	rows, err := s.db.Query("SELECT id FROM outputs WHERE created_at < ?", cutoff.UnixMilli())
	if err != nil {
		return err
	}
	candidates := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		candidates[id] = true
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if len(candidates) == 0 {
		return nil
	}
	jobRows, err := s.db.Query("SELECT output_id FROM shell_jobs WHERE output_id != ''")
	if err != nil {
		return err
	}
	for jobRows.Next() {
		var id string
		if err := jobRows.Scan(&id); err != nil {
			jobRows.Close()
			return err
		}
		delete(candidates, id)
	}
	if err := jobRows.Err(); err != nil {
		jobRows.Close()
		return err
	}
	jobRows.Close()
	messageRows, err := s.db.Query("SELECT parts_json FROM messages WHERE parts_json LIKE '%\"output_id\"%'")
	if err != nil {
		return err
	}
	for messageRows.Next() {
		var parts string
		if err := messageRows.Scan(&parts); err != nil {
			messageRows.Close()
			return err
		}
		var refs []struct {
			OutputID string `json:"output_id"`
		}
		if json.Unmarshal([]byte(parts), &refs) == nil {
			for _, ref := range refs {
				delete(candidates, ref.OutputID)
			}
		}
	}
	if err := messageRows.Err(); err != nil {
		messageRows.Close()
		return err
	}
	messageRows.Close()
	if len(candidates) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for id := range candidates {
		if _, err := tx.Exec("DELETE FROM outputs WHERE id = ? AND created_at < ?", id, cutoff.UnixMilli()); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// outputID makes an id no other output has.
func outputID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
