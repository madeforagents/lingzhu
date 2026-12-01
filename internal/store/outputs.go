package store

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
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

// outputID makes an id no other output has.
func outputID() (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}
