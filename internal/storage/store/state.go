package store

// LoadState reads a value kept under key in the app's state, for what the app keeps whole rather than in a table of its own.
func (s *Store) LoadState(key string) (string, bool, error) {
	return s.appState(key)
}

// SaveState keeps a value under key in the app's state, replacing what was there.
func (s *Store) SaveState(key, value string) error {
	_, err := s.db.Exec("INSERT INTO app_state (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
	return err
}
