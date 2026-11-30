package store

import "testing"

// The catalog body and its last check survive a reopened database.
func TestCatalogCacheRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	cache := CatalogCache{
		UpdatedAt: 1700000000000,
		Digest:    "digest",
		Body:      `{"p":{"models":{"m":{"reasoning":true}}}}`,
	}
	meta := CatalogMeta{UpdatedAt: 1700000001000, Digest: "digest", ETag: `"v1"`}
	if err := s.SaveCatalogCache(cache); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveCatalogMeta(meta); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	gotCache, gotMeta, found, err := s.LoadCatalogCache()
	if err != nil || !found {
		t.Fatalf("cache %+v %+v %v %v", gotCache, gotMeta, found, err)
	}
	if gotCache != cache || gotMeta != meta {
		t.Errorf("cache %+v meta %+v", gotCache, gotMeta)
	}
}

// A corrupt cached body is dropped instead of blocking the next fetch.
func TestCatalogCacheDropsCorruptBody(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES (?, ?)",
		catalogCacheKey, `{"updatedAt":1,"body":`,
	); err != nil {
		t.Fatal(err)
	}
	if _, _, found, err := s.LoadCatalogCache(); err != nil || found {
		t.Fatalf("found %v, err %v", found, err)
	}
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM app_state WHERE key = ?", catalogCacheKey).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Errorf("corrupt cache left %d rows", count)
	}
}
