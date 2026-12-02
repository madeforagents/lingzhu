package app

import (
	"context"
	"testing"
	"time"

	"lingzhu/internal/assistant/llm"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/storage/store"
)

// models.dev's levels stand in when a provider model carries none, and a prefix in a custom provider's model ID finds the catalog entry. The provider's own levels still win.
func TestApplyCatalog(t *testing.T) {
	a := newTestApp(t)
	catalog, err := provider.ParseCatalog([]byte(`{
		"test":{"id":"test","models":{
			"test":{"id":"test","reasoning":true,"reasoning_options":[{"type":"effort","values":["low","max"]}]},
			"own":{"id":"own","reasoning":true,"reasoning_options":[{"type":"effort","values":["low","max"]}]}
		}},
		"opencode-go":{"id":"opencode-go","models":{
			"prefixed":{"id":"prefixed","reasoning":true,"reasoning_options":[{"type":"effort","values":["high","max"]}]}
		}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	a.providers[0].Models = append(a.providers[0].Models,
		provider.Model{ID: "own", Name: "Own", Tools: true, ReasoningEfforts: []string{"high"}},
		provider.Model{ID: "opencode-go/prefixed", Name: "Prefixed", Tools: true},
	)
	a.applyCatalog(catalog)

	conv := a.current()
	conv.ModelProvider = "test"
	conv.ModelID = "test"
	if efforts := a.reasoningEfforts(conv); len(efforts) != 2 || efforts[1] != "max" {
		t.Errorf("catalog efforts %v", efforts)
	}

	conv.ModelID = "own"
	if efforts := a.reasoningEfforts(conv); len(efforts) != 1 || efforts[0] != "high" {
		t.Errorf("provider efforts %v", efforts)
	}

	conv.ModelID = "opencode-go/prefixed"
	if efforts := a.reasoningEfforts(conv); len(efforts) != 2 || efforts[0] != "high" {
		t.Errorf("prefixed efforts %v", efforts)
	}

	conv.ModelID = "test"
	conv.ReasoningEffort = "max"
	client, ok := a.modelFor(conv).(*llm.Client)
	if !ok || client.ReasoningEffort != "max" {
		t.Errorf("model effort %+v", a.modelFor(conv))
	}
}

// newTestAppWithStore returns the test app with its own SQLite database.
func newTestAppWithStore(t *testing.T) *App {
	t.Helper()
	a := newTestApp(t)
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return a
}

// Without a cache, the bundled snapshot is the boot-time floor and is not mistaken for a recent check.
func TestLoadCatalogSnapshot(t *testing.T) {
	a := newTestApp(t)
	a.loadCatalog()
	if a.catalog == nil {
		t.Fatal("no bundled catalog")
	}
	if !a.catalogUpdatedAt.IsZero() {
		t.Errorf("snapshot counted as a check at %v", a.catalogUpdatedAt)
	}
}

// The snapshot is not treated as a recent check, so the live request still runs on top of it.
func TestStartCatalogRefreshAfterSnapshot(t *testing.T) {
	a := newTestApp(t)
	a.loadCatalog()
	calls := 0
	a.catalogFetch = func(context.Context, string, string) ([]byte, string, bool, error) {
		calls++
		return nil, "", false, nil
	}
	a.StartCatalogRefresh()
	if calls != 1 {
		t.Errorf("%d fetches after loading the snapshot", calls)
	}
}

// A cached catalog and its metadata load before the first request.
func TestLoadCatalogCache(t *testing.T) {
	a := newTestAppWithStore(t)
	body := `{"test":{"models":{"test":{"reasoning":true,"reasoning_options":[{"type":"effort","values":["low","max"]}]}}}}`
	digest := catalogBodyDigest([]byte(body))
	if err := a.store.SaveCatalogCache(store.CatalogCache{
		UpdatedAt: 1000, Digest: digest, Body: body,
	}); err != nil {
		t.Fatal(err)
	}
	if err := a.store.SaveCatalogMeta(store.CatalogMeta{
		UpdatedAt: 2000, Digest: digest, ETag: `"v1"`,
	}); err != nil {
		t.Fatal(err)
	}
	a.loadCatalogCache()

	conv := a.current()
	conv.ModelProvider = "test"
	conv.ModelID = "test"
	if efforts := a.reasoningEfforts(conv); len(efforts) != 2 || efforts[1] != "max" {
		t.Errorf("cached efforts %v", efforts)
	}
	if a.catalogETag != `"v1"` || a.catalogDigest != digest || a.catalogUpdatedAt.UnixMilli() != 2000 {
		t.Errorf("cache metadata: etag %q digest %q at %v", a.catalogETag, a.catalogDigest, a.catalogUpdatedAt)
	}
}

// A changed body is cached; a 304 or a byte-identical body updates only the metadata and does not replace the parsed catalog.
func TestRefreshCatalogCache(t *testing.T) {
	a := newTestAppWithStore(t)
	body := `{"test":{"models":{"test":{"reasoning":true,"reasoning_options":[{"type":"effort","values":["low","max"]}]}}}}`
	digest := catalogBodyDigest([]byte(body))
	calls := 0
	a.catalogFetch = func(_ context.Context, _ string, etag string) ([]byte, string, bool, error) {
		calls++
		switch calls {
		case 1:
			if etag != "" {
				t.Errorf("first etag %q", etag)
			}
			return []byte(body), `"v1"`, false, nil
		case 2:
			if etag != `"v1"` {
				t.Errorf("second etag %q", etag)
			}
			return nil, `"v1"`, true, nil
		default:
			if etag != `"v1"` {
				t.Errorf("third etag %q", etag)
			}
			return []byte(body), `"v2"`, false, nil
		}
	}

	a.refreshCatalog(true)
	cache, meta, found, err := a.store.LoadCatalogCache()
	if err != nil || !found {
		t.Fatalf("cache %+v %+v %v %v", cache, meta, found, err)
	}
	if cache.Body != body || cache.Digest != digest || meta.ETag != `"v1"` {
		t.Errorf("first cache %+v meta %+v", cache, meta)
	}

	a.catalogUpdatedAt = time.Now().Add(-catalogRefreshInterval)
	a.refreshCatalog(false)
	cache, meta, found, err = a.store.LoadCatalogCache()
	if err != nil || !found || cache.Body != body || meta.ETag != `"v1"` {
		t.Errorf("304 cache %+v meta %+v %v %v", cache, meta, found, err)
	}

	before := a.catalog
	a.catalogUpdatedAt = time.Now().Add(-catalogRefreshInterval)
	a.refreshCatalog(false)
	if calls != 3 {
		t.Fatalf("%d fetches", calls)
	}
	if a.catalog != before {
		t.Error("an unchanged body replaced the parsed catalog")
	}
	if a.catalogETag != `"v2"` {
		t.Errorf("etag after an unchanged body %q", a.catalogETag)
	}
}

// A check made within the refresh interval is skipped; a forced check is not.
func TestRefreshCatalogSkipsFreshCache(t *testing.T) {
	a := newTestApp(t)
	a.catalogUpdatedAt = time.Now()
	calls := 0
	a.catalogFetch = func(context.Context, string, string) ([]byte, string, bool, error) {
		calls++
		return nil, "", false, nil
	}
	a.RefreshCatalog()
	if calls != 0 {
		t.Errorf("%d fetches within the refresh interval", calls)
	}
	a.refreshCatalog(true)
	if calls != 1 {
		t.Errorf("%d fetches after a forced refresh", calls)
	}
}

// RefreshModels replaces the cached catalog and keeps the models the user hid.
func TestRefreshModels(t *testing.T) {
	a := newTestApp(t)
	a.providers[0].ModelsPath = "/models"
	a.providers[0].Models[0].Disabled = true
	lister := &fakeLister{
		models: []provider.Model{
			{ID: "test", Name: "Test", Tools: true, ReasoningEfforts: []string{"low", "high", "max"}},
			{ID: "other", Name: "Other", Tools: true},
		},
		called: make(chan struct{}),
	}
	a.lister = lister
	a.RefreshModels()
	if cfg, _ := a.providerByID("test"); len(cfg.Models) != 2 {
		t.Fatalf("models %+v", cfg.Models)
	} else if cfg.Models[0].ID != "test" || !cfg.Models[0].Disabled ||
		len(cfg.Models[0].ReasoningEfforts) != 3 || cfg.Models[1].ID != "other" {
		t.Errorf("refreshed models %+v", cfg.Models)
	}
}

// A model list fetched from a provider that has since changed is dropped.
func TestApplyModelsDropsStaleConfig(t *testing.T) {
	a := newTestApp(t)
	stale := a.providers[0]
	a.providers[0].BaseURL = "http://127.0.0.1:1/v1"
	a.applyModels(stale, "", []provider.Model{{ID: "old", Name: "Old", Tools: true}})
	cfg, _ := a.providerByID("test")
	if len(cfg.Models) != 1 || cfg.Models[0].ID != "test" {
		t.Errorf("models after a stale refresh: %+v", cfg.Models)
	}
}

// An empty catalog leaves the cached models in place.
func TestRefreshModelsKeepsCache(t *testing.T) {
	a := newTestApp(t)
	a.providers[0].ModelsPath = "/models"
	a.lister = &fakeLister{called: make(chan struct{})}
	a.RefreshModels()
	if cfg, _ := a.providerByID("test"); len(cfg.Models) != 1 || cfg.Models[0].ID != "test" {
		t.Errorf("models after an empty refresh: %+v", cfg.Models)
	}
}
