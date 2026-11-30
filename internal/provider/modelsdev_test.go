package provider

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// The catalog reads both the v1 reasoning_options shape and the v2
// capabilities.reasoning shape.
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
		}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	if info, ok := catalog.Lookup("opencode-go", "deepseek-v4.1-flash"); !ok ||
		len(info.Efforts) != 3 || info.Efforts[2] != "max" {
		t.Errorf("deepseek info %+v, %v", info, ok)
	}
	if info, ok := catalog.Lookup("opencode-go", "hungerg-free"); !ok ||
		!info.Supported || len(info.Efforts) != 0 {
		t.Errorf("hunger info %+v, %v", info, ok)
	}
	if info, ok := catalog.Lookup("openai", "gpt-5.6"); !ok ||
		!info.Toggle || len(info.Efforts) != 3 || info.Efforts[0] != "none" {
		t.Errorf("gpt info %+v, %v", info, ok)
	}
	if info, ok := catalog.Lookup("v2", "m"); !ok ||
		len(info.Efforts) != 2 || info.Efforts[1] != "xhigh" {
		t.Errorf("v2 info %+v, %v", info, ok)
	}
	if info, ok := catalog.Lookup("custom", "vendor/m"); !ok || len(info.Efforts) != 2 {
		t.Errorf("canonical info %+v, %v", info, ok)
	}
	if info, ok := catalog.Lookup("custom", "opencode-go/hungerg-free"); !ok || !info.Supported {
		t.Errorf("prefixed info %+v, %v", info, ok)
	}
}

// Catalog metadata fills only what a provider's list leaves out.
func TestCatalogEnrich(t *testing.T) {
	catalog, err := ParseCatalog([]byte(`{
		"p":{"id":"p","models":{
			"a":{"id":"a","reasoning":true,"reasoning_options":[{"type":"effort","values":["low","high"]}]},
			"b":{"id":"b","reasoning":true,"reasoning_options":[{"type":"effort","values":["low","high"]}]}
		}}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	models := catalog.Enrich("p", []Model{
		{ID: "a"},
		{ID: "b", Reasoning: true, ReasoningEfforts: []string{"max"}},
	})
	if len(models[0].ReasoningEfforts) != 2 || models[0].ReasoningEfforts[1] != "high" || !models[0].Reasoning {
		t.Errorf("filled model %+v", models[0])
	}
	if len(models[1].ReasoningEfforts) != 1 || models[1].ReasoningEfforts[0] != "max" {
		t.Errorf("provider's own efforts were overwritten: %+v", models[1])
	}
}

// An unchanged catalog is a 304 and keeps the caller's copy.
func TestFetchCatalogETag(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("ETag", `"v1"`)
		io.WriteString(w, `{"p":{"id":"p","models":{"a":{"id":"a","reasoning":true}}}}`)
	}))
	defer srv.Close()
	catalog, etag, notModified, err := FetchCatalog(context.Background(), srv.Client(), srv.URL, "")
	if err != nil || notModified || catalog == nil || etag != `"v1"` {
		t.Fatalf("first fetch: %+v %q %v %v", catalog, etag, notModified, err)
	}
	catalog, _, notModified, err = FetchCatalog(context.Background(), srv.Client(), srv.URL, etag)
	if err != nil || !notModified || catalog != nil {
		t.Fatalf("second fetch: %+v %v %v", catalog, notModified, err)
	}
}
