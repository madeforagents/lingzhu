package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The catalog reads both the v1 reasoning_options shape and the v2
// capabilities.reasoning shape, keeping only models with a level to choose.
func TestParseCatalog(t *testing.T) {
	catalog, err := ParseCatalog([]byte(`{
		"opencode-go":{"id":"opencode-go","models":{
			"deepseek-v4.1-flash":{"id":"deepseek-v4.1-flash","reasoning":true,"reasoning_options":[{"type":"effort","values":["low","high","max"]}]},
			"hungerg-free":{"id":"hungerg-free","reasoning":true,"reasoning_options":[]}
		}},
		"openai":{"id":"openai","models":{
			"gpt-5.6":{"id":"gpt-5.6","reasoning":true,"reasoning_options":[{"type":"toggle"},{"type":"effort","values":["none","low","high"]}]}
		}},
		"v2":{"id":"v2","models":{
			"m":{"id":"m","canonical_id":"vendor/m","capabilities":{"reasoning":{"supported":true,"effort":["low","xhigh"]}}}
		}},
		"shared":{"id":"shared","models":{
			"s":{"id":"s","reasoning":true,"reasoning_options":[{"type":"effort","values":["low","max"]}]}
		}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if efforts := catalog.Lookup("opencode-go", "deepseek-v4.1-flash"); len(efforts) != 3 || efforts[2] != "max" {
		t.Errorf("deepseek efforts %v", efforts)
	}
	if efforts := catalog.Lookup("opencode-go", "hungerg-free"); len(efforts) != 0 {
		t.Errorf("hunger efforts %v", efforts)
	}
	if efforts := catalog.Lookup("openai", "gpt-5.6"); len(efforts) != 3 || efforts[0] != "none" {
		t.Errorf("gpt efforts %v", efforts)
	}
	if efforts := catalog.Lookup("v2", "m"); len(efforts) != 2 || efforts[1] != "xhigh" {
		t.Errorf("v2 efforts %v", efforts)
	}
	if efforts := catalog.Lookup("custom", "vendor/m"); len(efforts) != 2 {
		t.Errorf("canonical efforts %v", efforts)
	}
	if efforts := catalog.Lookup("custom", "opencode-go/hungerg-free"); len(efforts) != 0 {
		t.Errorf("prefixed efforts %v", efforts)
	}
	if efforts := catalog.Lookup("custom", "opencode-go/deepseek-v4.1-flash"); len(efforts) != 3 {
		t.Errorf("prefixed deepseek efforts %v", efforts)
	}
	if efforts := catalog.Lookup("custom", "s"); len(efforts) != 2 {
		t.Errorf("unique model efforts %v", efforts)
	}
}

// A model ID shared by providers with different levels is ambiguous, so the
// catalog does not guess.
func TestCatalogLookupSharedModel(t *testing.T) {
	catalog, err := ParseCatalog([]byte(`{
		"a":{"models":{"m":{"reasoning":true,"reasoning_options":[{"type":"effort","values":["low"]}]}}},
		"b":{"models":{"m":{"reasoning":true,"reasoning_options":[{"type":"effort","values":["high"]}]}}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if efforts := catalog.Lookup("custom", "m"); len(efforts) != 0 {
		t.Errorf("ambiguous efforts %v", efforts)
	}
}

// The snapshot compiled into the app parses and carries current levels.
func TestBundledCatalog(t *testing.T) {
	catalog := BundledCatalog()
	if catalog == nil {
		t.Fatal("no bundled catalog")
	}
	if efforts := catalog.Lookup("opencode-go", "deepseek-v4.1-flash"); len(efforts) == 0 {
		t.Errorf("bundled efforts %v", efforts)
	}
}

// A fetch returns the raw body for the cache, and an unchanged catalog is a
// 304 with no body.
func TestFetchCatalogBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		io.WriteString(w, `{"p":{"id":"p","models":{"a":{"id":"a","reasoning":true}}}}`)
	}))
	defer srv.Close()
	body, etag, notModified, err := FetchCatalogBody(context.Background(), srv.Client(), srv.URL, "")
	if err != nil || notModified || len(body) == 0 || etag != `"v1"` {
		t.Fatalf("first fetch: %q %q %v %v", body, etag, notModified, err)
	}
	body, etag, notModified, err = FetchCatalogBody(context.Background(), srv.Client(), srv.URL, etag)
	if err != nil || !notModified || body != nil || etag != `"v1"` {
		t.Fatalf("second fetch: %q %q %v %v", body, etag, notModified, err)
	}
}
