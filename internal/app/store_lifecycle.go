package app

import "lingzhu/internal/storage/store"

// openStore opens the SQLite database once.
func (a *App) openStore() error {
	if a.store != nil {
		return nil
	}
	s, err := store.Open(a.dataDir)
	if err != nil {
		return err
	}
	a.store = s
	return nil
}
