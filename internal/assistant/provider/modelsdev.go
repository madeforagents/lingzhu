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

// CatalogURL is the catalog OpenCode reads its model metadata from: every model type it keeps, with the hidden OpenAI subscription lists included.
const CatalogURL = "https://models.opencode.ai/experimental/v2.0/api.json?type=chat,decision,image,video,realtime,embedding,transcription&include=openai-codex,openai-chatgpt"

// Catalog keeps what the catalog names for known providers and models — effort levels, limits and prices — indexed for the lookups a provider's own model list needs.
type Catalog struct {
	providers map[string]map[string]catalogInfo
	canonical map[string]catalogInfo
	byModel   map[string][]catalogInfo
}

// catalogInfo is one catalog model's effort levels, limits and price.
type catalogInfo struct {
	Efforts []string
	Inputs  []string
	Context int
	Output  int
	Cost    ModelCost
}

// ModelInfo is the catalog's limits, price and input kinds for one model.
type ModelInfo struct {
	ContextWindow int
	MaxOutput     int
	Cost          ModelCost
	Inputs        []string
}

// ModelCost is a model's price in USD per million tokens; a zero part means the catalog names no price for it.
type ModelCost struct {
	Input      float64
	Output     float64
	CacheRead  float64
	CacheWrite float64
}

type catalogProvider struct {
	Models map[string]catalogModel `json:"models"`
}

type catalogModel struct {
	CanonicalID      string          `json:"canonical_id"`
	Reasoning        json.RawMessage `json:"reasoning"`
	ReasoningOptions json.RawMessage `json:"reasoning_options"`
	Limit            *struct {
		Context int `json:"context"`
		Output  int `json:"output"`
	} `json:"limit"`
	Cost         json.RawMessage `json:"cost"`
	Capabilities *struct {
		Reasoning json.RawMessage `json:"reasoning"`
		Input     []string        `json:"input"`
	} `json:"capabilities"`
}

// ParseCatalog reads a catalog in the v1 shape with reasoning_options or the v2 shape with capabilities.reasoning. Models that name neither an effort, a limit nor a price are left out.
func ParseCatalog(body []byte) (*Catalog, error) {
	var source map[string]catalogProvider
	if err := json.Unmarshal(body, &source); err != nil {
		return nil, fmt.Errorf("provider: catalog: %w", err)
	}
	catalog := &Catalog{
		providers: make(map[string]map[string]catalogInfo, len(source)),
		canonical: map[string]catalogInfo{},
		byModel:   map[string][]catalogInfo{},
	}
	for providerID, provider := range source {
		models := make(map[string]catalogInfo, len(provider.Models))
		for modelID, model := range provider.Models {
			info := catalogInfo{
				Efforts: catalogEfforts(model),
				Cost:    catalogCost(model.Cost),
			}
			if model.Capabilities != nil {
				info.Inputs = model.Capabilities.Input
			}
			if model.Limit != nil {
				info.Context = model.Limit.Context
				info.Output = model.Limit.Output
			}
			if len(info.Efforts) == 0 && len(info.Inputs) == 0 && info.Context == 0 && info.Output == 0 && info.Cost == (ModelCost{}) {
				continue
			}
			models[modelID] = info
			if canonical := strings.TrimSpace(model.CanonicalID); canonical != "" {
				catalog.canonical[canonical] = info
			}
			catalog.byModel[modelID] = rememberInfo(catalog.byModel[modelID], info)
		}
		catalog.providers[providerID] = models
	}
	return catalog, nil
}

// catalogPrice is one side of a v2 cost: a price per million tokens and what cached tokens cost instead.
type catalogPrice struct {
	Price float64 `json:"price"`
	Cache *struct {
		Read  *float64 `json:"read"`
		Write *float64 `json:"write"`
	} `json:"cache"`
}

// catalogCost reads a model's price from the v2 shape (per modality) or the v1 shape (plain numbers).
func catalogCost(raw json.RawMessage) ModelCost {
	if len(raw) == 0 {
		return ModelCost{}
	}
	var cost struct {
		Text *struct {
			Input  catalogPrice `json:"input"`
			Output catalogPrice `json:"output"`
		} `json:"text"`
		Input      *float64 `json:"input"`
		Output     *float64 `json:"output"`
		CacheRead  *float64 `json:"cache_read"`
		CacheWrite *float64 `json:"cache_write"`
	}
	if err := json.Unmarshal(raw, &cost); err != nil {
		return ModelCost{}
	}
	var out ModelCost
	if cost.Text != nil {
		out.Input = cost.Text.Input.Price
		out.Output = cost.Text.Output.Price
		if cache := cost.Text.Input.Cache; cache != nil {
			if cache.Read != nil {
				out.CacheRead = *cache.Read
			}
			if cache.Write != nil {
				out.CacheWrite = *cache.Write
			}
		}
	}
	if cost.Input != nil {
		out.Input = *cost.Input
	}
	if cost.Output != nil {
		out.Output = *cost.Output
	}
	if cost.CacheRead != nil {
		out.CacheRead = *cost.CacheRead
	}
	if cost.CacheWrite != nil {
		out.CacheWrite = *cost.CacheWrite
	}
	return out
}

// FetchCatalogBody downloads the raw catalog, using etag to skip an unchanged body. notModified reports a 304, with the previous catalog still current. The caller caches the body and parses it.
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

// Lookup finds a model's effort levels: by provider and model, by a provider prefix some gateways put in the model ID, by canonical ID, or by a model ID only one catalog entry has.
func (c *Catalog) Lookup(providerID, modelID string) []string {
	if c == nil {
		return nil
	}
	if info, ok := c.lookup(providerID, modelID); ok && len(info.Efforts) > 0 {
		return info.Efforts
	}
	if info, ok := c.canonical[modelID]; ok && len(info.Efforts) > 0 {
		return info.Efforts
	}
	var found []string
	candidates := 0
	for _, info := range c.byModel[modelID] {
		if len(info.Efforts) > 0 {
			candidates++
			found = info.Efforts
		}
	}
	if candidates == 1 {
		return found
	}
	return nil
}

// LookupInfo finds a model's limits and price the way Lookup finds its effort levels.
func (c *Catalog) LookupInfo(providerID, modelID string) (ModelInfo, bool) {
	info, ok := c.lookup(providerID, modelID)
	if !ok {
		return ModelInfo{}, false
	}
	return ModelInfo{ContextWindow: info.Context, MaxOutput: info.Output, Cost: info.Cost, Inputs: info.Inputs}, true
}

// lookup is the shared walk behind Lookup and LookupInfo.
func (c *Catalog) lookup(providerID, modelID string) (catalogInfo, bool) {
	if c == nil {
		return catalogInfo{}, false
	}
	provider, id := providerID, modelID
	for {
		if models := c.providers[provider]; models != nil {
			if info, ok := models[id]; ok {
				return info, true
			}
		}
		slash := strings.IndexByte(id, '/')
		if slash <= 0 {
			break
		}
		provider, id = id[:slash], id[slash+1:]
	}
	if info, ok := c.canonical[modelID]; ok {
		return info, true
	}
	if list := c.byModel[modelID]; len(list) == 1 {
		return list[0], true
	}
	return catalogInfo{}, false
}

// catalogEfforts reads one catalog model's effort levels, preferring the catalog's reasoning object over its older reasoning_options list.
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

// rememberInfo keeps one entry per distinct info, so a model ID shared by providers stays unambiguous only when they agree.
func rememberInfo(list []catalogInfo, info catalogInfo) []catalogInfo {
	for _, existing := range list {
		if slices.Equal(existing.Efforts, info.Efforts) && slices.Equal(existing.Inputs, info.Inputs) && existing.Context == info.Context && existing.Output == info.Output && existing.Cost == info.Cost {
			return list
		}
	}
	return append(list, info)
}
