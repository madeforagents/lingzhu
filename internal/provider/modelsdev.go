package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
)

// CatalogURL is the catalog OpenCode reads its model metadata from: every
// model type it keeps, with the hidden OpenAI subscription lists included.
const CatalogURL = "https://models.opencode.ai/experimental/v2.0/api.json?type=chat,decision,image,video,realtime,embedding,transcription&include=openai-codex,openai-chatgpt"

// Catalog keeps the effort levels the catalog names for known providers and
// models, indexed for the lookups a provider's own model list needs.
type Catalog struct {
	providers map[string]map[string][]string
	canonical map[string][]string
	byModel   map[string][][]string
}

type catalogProvider struct {
	Models map[string]catalogModel `json:"models"`
}

type catalogModel struct {
	CanonicalID      string          `json:"canonical_id"`
	Reasoning        json.RawMessage `json:"reasoning"`
	ReasoningOptions json.RawMessage `json:"reasoning_options"`
	Capabilities     *struct {
		Reasoning json.RawMessage `json:"reasoning"`
	} `json:"capabilities"`
}

// ParseCatalog reads a catalog in the v1 shape with reasoning_options or the
// v2 shape with capabilities.reasoning. Models that name no effort are left
// out: they offer no level to choose.
func ParseCatalog(body []byte) (*Catalog, error) {
	var source map[string]catalogProvider
	if err := json.Unmarshal(body, &source); err != nil {
		return nil, fmt.Errorf("provider: catalog: %w", err)
	}
	catalog := &Catalog{
		providers: make(map[string]map[string][]string, len(source)),
		canonical: map[string][]string{},
		byModel:   map[string][][]string{},
	}
	for providerID, provider := range source {
		models := make(map[string][]string, len(provider.Models))
		for modelID, model := range provider.Models {
			efforts := catalogEfforts(model)
			if len(efforts) == 0 {
				continue
			}
			models[modelID] = efforts
			if canonical := strings.TrimSpace(model.CanonicalID); canonical != "" {
				catalog.canonical[canonical] = efforts
			}
			catalog.byModel[modelID] = rememberEfforts(catalog.byModel[modelID], efforts)
		}
		catalog.providers[providerID] = models
	}
	return catalog, nil
}

// FetchCatalogBody downloads the raw catalog, using etag to skip an
// unchanged body. notModified reports a 304, with the previous catalog still
// current. The caller caches the body and parses it.
func FetchCatalogBody(ctx context.Context, client *http.Client, url, etag string) (body []byte, nextETag string, notModified bool, err error) {
	if client == nil {
		client = http.DefaultClient
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, etag, false, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, etag, false, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotModified {
		return nil, etag, true, nil
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, etag, false, fmt.Errorf("provider: catalog returned %s", resp.Status)
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, etag, false, err
	}
	return body, resp.Header.Get("ETag"), false, nil
}

// Lookup finds a model's effort levels: by provider and model, by a provider
// prefix some gateways put in the model ID, by canonical ID, or by a model ID
// only one catalog entry has.
func (c *Catalog) Lookup(providerID, modelID string) []string {
	if c == nil {
		return nil
	}
	provider, id := providerID, modelID
	for {
		if models := c.providers[provider]; models != nil {
			if efforts, ok := models[id]; ok {
				return efforts
			}
		}
		slash := strings.IndexByte(id, '/')
		if slash <= 0 {
			break
		}
		provider, id = id[:slash], id[slash+1:]
	}
	if efforts, ok := c.canonical[modelID]; ok {
		return efforts
	}
	if list := c.byModel[modelID]; len(list) == 1 {
		return list[0]
	}
	return nil
}

// catalogEfforts reads one catalog model's effort levels, preferring the
// catalog's reasoning object over its older reasoning_options list.
func catalogEfforts(model catalogModel) []string {
	raw := model.Reasoning
	if model.Capabilities != nil {
		if capabilities := model.Capabilities.Reasoning; len(capabilities) > 0 && string(capabilities) != "null" {
			raw = capabilities
		}
	}
	if efforts := reasoningEfforts(raw); len(efforts) > 0 {
		return efforts
	}
	return parseReasoningLevels(model.ReasoningOptions)
}

// rememberEfforts keeps one entry per distinct level list, so a model ID
// shared by providers with the same levels is still unambiguous.
func rememberEfforts(list [][]string, efforts []string) [][]string {
	for _, existing := range list {
		if slices.Equal(existing, efforts) {
			return list
		}
	}
	return append(list, efforts)
}
