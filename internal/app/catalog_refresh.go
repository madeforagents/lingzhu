package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"time"

	"lingzhu/internal/provider"
	"lingzhu/internal/store"
)

// catalogRefreshInterval is how often the app checks the catalog, as OpenCode
// refreshes its catalog.
const catalogRefreshInterval = 5 * time.Minute

// catalogRequestTimeout matches OpenCode's catalog request timeout.
const catalogRequestTimeout = 10 * time.Second

// catalogFetcher downloads the raw catalog; tests replace it.
type catalogFetcher func(ctx context.Context, url, etag string) (body []byte, nextETag string, notModified bool, err error)

// fetchCatalog downloads the raw catalog from models.opencode.ai.
func fetchCatalog(ctx context.Context, url, etag string) ([]byte, string, bool, error) {
	return provider.FetchCatalogBody(ctx, nil, url, etag)
}

// catalogUpdate is a fetched catalog ready to apply on the UI thread. A nil
// catalog means the body did not change, so only the cache metadata moves.
type catalogUpdate struct {
	catalog   *provider.Catalog
	etag      string
	digest    string
	updatedAt time.Time
}

// StartCatalogRefresh checks the catalog and keeps checking it while the app
// runs. Load has already put the cached catalog or bundled snapshot in place,
// so the first frame can use it; the background check follows OpenCode's
// five-minute cadence.
func (a *App) StartCatalogRefresh() {
	a.stopCatalogRefresh()
	a.loadCatalog()
	a.RefreshCatalog()
	a.scheduleCatalogRefresh()
}

// loadCatalog puts the cached catalog in place, or the bundled snapshot when
// there is no usable cache. The snapshot is only a boot-time floor; without a
// cache timestamp the live check still runs.
func (a *App) loadCatalog() {
	if a.catalog != nil {
		return
	}
	if !a.loadCatalogCache() {
		a.applyCatalog(provider.BundledCatalog())
	}
}

// loadCatalogCache puts the last good catalog in place. A corrupt body is
// dropped, as OpenCode drops one. It reports whether a cache was used.
func (a *App) loadCatalogCache() bool {
	if a.store == nil {
		return false
	}
	cache, meta, found, err := a.store.LoadCatalogCache()
	if err != nil || !found {
		return false
	}
	catalog, err := provider.ParseCatalog([]byte(cache.Body))
	if err != nil {
		_ = a.store.ClearCatalogCache()
		return false
	}
	a.applyCatalog(catalog)
	a.catalogETag = meta.ETag
	a.catalogDigest = cache.Digest
	if a.catalogDigest == "" {
		a.catalogDigest = meta.Digest
	}
	updatedAt := meta.UpdatedAt
	if updatedAt == 0 {
		updatedAt = cache.UpdatedAt
	}
	if updatedAt > 0 {
		a.catalogUpdatedAt = time.UnixMilli(updatedAt)
	}
	return true
}

// scheduleCatalogRefresh runs the next catalog check on the UI thread.
func (a *App) scheduleCatalogRefresh() {
	if a.closed || a.Win == nil {
		return
	}
	a.catalogTimer = time.AfterFunc(catalogRefreshInterval, func() {
		a.update(func() {
			if a.closed {
				return
			}
			a.RefreshCatalog()
			a.scheduleCatalogRefresh()
		})
	})
}

// stopCatalogRefresh ends the periodic catalog refresh.
func (a *App) stopCatalogRefresh() {
	if a.catalogTimer != nil {
		a.catalogTimer.Stop()
		a.catalogTimer = nil
	}
}

// RefreshCatalog checks the catalog in the background, keeping the last good
// catalog when the request fails or returns no change.
func (a *App) RefreshCatalog() {
	a.refreshCatalog(false)
}

// refreshCatalog skips a check made within the refresh interval, sends the
// stored ETag, and drops the body when it is unchanged. force bypasses both
// the interval and the ETag, as OpenCode's refresh(true) does.
func (a *App) refreshCatalog(force bool) {
	if a.closed {
		return
	}
	if !force && !a.catalogUpdatedAt.IsZero() && time.Since(a.catalogUpdatedAt) < catalogRefreshInterval {
		return
	}
	if !a.catalogMu.TryLock() {
		return
	}
	etag := a.catalogETag
	if force {
		etag = ""
	}
	digest := a.catalogDigest
	storedETag := a.catalogETag
	fetch := func() ([]byte, string, bool, error) {
		ctx, cancel := context.WithTimeout(context.Background(), catalogRequestTimeout)
		defer cancel()
		return a.catalogFetch(ctx, provider.CatalogURL, etag)
	}
	if a.Win == nil {
		defer a.catalogMu.Unlock()
		body, nextETag, notModified, err := fetch()
		if err != nil {
			return
		}
		if update, ok := a.prepareCatalog(body, nextETag, notModified, storedETag, digest); ok {
			a.applyCatalogUpdate(update)
		}
		return
	}
	go func() {
		defer a.catalogMu.Unlock()
		body, nextETag, notModified, err := fetch()
		if err != nil {
			return
		}
		update, ok := a.prepareCatalog(body, nextETag, notModified, storedETag, digest)
		if !ok {
			return
		}
		a.update(func() {
			if a.closed {
				return
			}
			a.applyCatalogUpdate(update)
		})
	}()
}

// prepareCatalog parses and caches a fetched body in the background. It
// writes only the small metadata row when the body is unchanged.
func (a *App) prepareCatalog(body []byte, etag string, notModified bool, storedETag, storedDigest string) (catalogUpdate, bool) {
	now := time.Now()
	if notModified {
		if etag == "" {
			etag = storedETag
		}
		a.saveCatalogMeta(now, storedDigest, etag)
		return catalogUpdate{etag: etag, digest: storedDigest, updatedAt: now}, true
	}
	if len(body) == 0 {
		return catalogUpdate{}, false
	}
	digest := catalogBodyDigest(body)
	if storedDigest != "" && digest == storedDigest {
		if etag == "" {
			etag = storedETag
		}
		a.saveCatalogMeta(now, digest, etag)
		return catalogUpdate{etag: etag, digest: digest, updatedAt: now}, true
	}
	catalog, err := provider.ParseCatalog(body)
	if err != nil {
		return catalogUpdate{}, false
	}
	if a.store != nil {
		// Best effort, as OpenCode's cache writes are. If the body write
		// fails, keep the old ETag and digest so the next check retries and
		// the metadata never claims a body that was not stored.
		err := a.store.SaveCatalogCache(store.CatalogCache{
			UpdatedAt: now.UnixMilli(),
			Digest:    digest,
			Body:      string(body),
		})
		if err == nil {
			a.saveCatalogMeta(now, digest, etag)
			return catalogUpdate{catalog: catalog, etag: etag, digest: digest, updatedAt: now}, true
		}
		return catalogUpdate{catalog: catalog, etag: storedETag, digest: storedDigest, updatedAt: now}, true
	}
	return catalogUpdate{catalog: catalog, etag: etag, digest: digest, updatedAt: now}, true
}

// saveCatalogMeta records a successful check without touching the body.
func (a *App) saveCatalogMeta(updatedAt time.Time, digest, etag string) {
	if a.store == nil {
		return
	}
	_ = a.store.SaveCatalogMeta(store.CatalogMeta{
		UpdatedAt: updatedAt.UnixMilli(),
		Digest:    digest,
		ETag:      etag,
	})
}

// applyCatalogUpdate moves the fetched metadata and body into the app on the
// UI thread.
func (a *App) applyCatalogUpdate(update catalogUpdate) {
	a.catalogETag = update.etag
	a.catalogDigest = update.digest
	a.catalogUpdatedAt = update.updatedAt
	if update.catalog != nil {
		a.applyCatalog(update.catalog)
	}
}

// catalogBodyDigest hashes a catalog body so an unchanged body can skip
// parsing and invalidation.
func catalogBodyDigest(body []byte) string {
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// applyCatalog keeps the catalog the composer reads levels from.
// It is a runtime overlay: the providers' own model lists stay as fetched
// and always win over the catalog.
func (a *App) applyCatalog(catalog *provider.Catalog) {
	if catalog != nil {
		a.catalog = catalog
	}
}
