package provider

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"io"
	"sync"
)

// Refresh the bundled snapshot with `go generate ./internal/assistant/provider`.
//
//go:generate go run ./cmd/catalog-snapshot

// modelsdev_snapshot.json.gz is the catalog compiled into the app, as
// OpenCode bundles its snapshot.txt. It is the boot-time floor when no cache
// exists and the live fetch is unavailable.
//
//go:embed modelsdev_snapshot.json.gz
var catalogSnapshot []byte

// bundledCatalog decodes the snapshot once per process.
var bundledCatalog = sync.OnceValue(func() *Catalog {
	reader, err := gzip.NewReader(bytes.NewReader(catalogSnapshot))
	if err != nil {
		return nil
	}
	defer reader.Close()
	body, err := io.ReadAll(reader)
	if err != nil {
		return nil
	}
	catalog, err := ParseCatalog(body)
	if err != nil {
		return nil
	}
	return catalog
})

// BundledCatalog returns the catalog compiled into the app, or nil when the snapshot cannot be read.
func BundledCatalog() *Catalog {
	return bundledCatalog()
}
