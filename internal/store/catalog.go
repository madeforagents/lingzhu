package store

import (
	"database/sql"
	"encoding/json"
	"errors"
)

// Catalog cache keys are versioned so a catalog written for another query or
// shape is never read, as opencode versions its models.dev cache.
const (
	catalogCacheKey = "models-dev:v4:catalog"
	catalogMetaKey  = "models-dev:v4:catalog:meta"
)

// CatalogCache is the raw models.dev catalog and when it was written. The
// body stays raw so the caller can parse it and compare its digest.
type CatalogCache struct {
	UpdatedAt int64  `json:"updatedAt"`
	Digest    string `json:"digest,omitempty"`
	Body      string `json:"body"`
}

// CatalogMeta records the last catalog check. It is stored apart from the
// body so a 304 or an unchanged body rewrites only this small row.
type CatalogMeta struct {
	UpdatedAt int64  `json:"updatedAt"`
	Digest    string `json:"digest,omitempty"`
	ETag      string `json:"etag,omitempty"`
}

// LoadCatalogCache reads the cached catalog and its last check. found is
// false when there is no usable cache; a corrupt body is dropped.
func (s *Store) LoadCatalogCache() (cache CatalogCache, meta CatalogMeta, found bool, err error) {
	value, ok, err := s.appState(catalogCacheKey)
	if err != nil || !ok {
		return CatalogCache{}, CatalogMeta{}, false, err
	}
	if err := json.Unmarshal([]byte(value), &cache); err != nil || cache.Body == "" {
		_ = s.ClearCatalogCache()
		return CatalogCache{}, CatalogMeta{}, false, nil
	}

	if value, ok, err := s.appState(catalogMetaKey); err != nil {
		return CatalogCache{}, CatalogMeta{}, false, err
	} else if ok {
		if err := json.Unmarshal([]byte(value), &meta); err != nil {
			meta = CatalogMeta{UpdatedAt: cache.UpdatedAt, Digest: cache.Digest}
		}
	} else {
		meta = CatalogMeta{UpdatedAt: cache.UpdatedAt, Digest: cache.Digest}
	}
	return cache, meta, true, nil
}

// SaveCatalogCache writes the raw catalog and its digest.
func (s *Store) SaveCatalogCache(cache CatalogCache) error {
	return s.saveAppState(catalogCacheKey, cache)
}

// SaveCatalogMeta writes the last catalog check.
func (s *Store) SaveCatalogMeta(meta CatalogMeta) error {
	return s.saveAppState(catalogMetaKey, meta)
}

// ClearCatalogCache forgets the cached catalog and its last check.
func (s *Store) ClearCatalogCache() error {
	_, err := s.db.Exec("DELETE FROM app_state WHERE key IN (?, ?)", catalogCacheKey, catalogMetaKey)
	return err
}

// appState reads one key/value row, reporting whether it exists.
func (s *Store) appState(key string) (string, bool, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM app_state WHERE key = ?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return value, true, nil
}

// saveAppState writes one key/value row.
func (s *Store) saveAppState(key string, value any) error {
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		key, string(data),
	)
	return err
}
