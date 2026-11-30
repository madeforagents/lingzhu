package provider

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// ModelsDevURL is the public models.dev catalog OpenCode builds its model
// metadata from.
const ModelsDevURL = "https://models.dev/api.json"

// ReasoningInfo is a model's reasoning controls, as the models.dev catalog
// describes them.
type ReasoningInfo struct {
	Supported bool
	Toggle    bool
	Efforts   []string
	Budget    *ReasoningBudget
}

// Catalog keeps the reasoning metadata of known providers and models,
// indexed for the lookups a provider's own model list needs.
type Catalog struct {
	providers map[string]map[string]ReasoningInfo
	canonical map[string]ReasoningInfo
	byModel   map[string][]ReasoningInfo
}

type catalogProvider struct {
	ID     string                  `json:"id"`
	Models map[string]catalogModel `json:"models"`
}

type catalogModel struct {
	ID               string          `json:"id"`
	CanonicalID      string          `json:"canonical_id"`
	Reasoning        json.RawMessage `json:"reasoning"`
	ReasoningOptions json.RawMessage `json:"reasoning_options"`
	Capabilities     *struct {
		Reasoning json.RawMessage `json:"reasoning"`
	} `json:"capabilities"`
}

// ParseCatalog reads a models.dev catalog, in the v1 shape with
// reasoning_options or the v2 shape with capabilities.reasoning.
func ParseCatalog(body []byte) (*Catalog, error) {
	var source map[string]catalogProvider
	if err := json.Unmarshal(body, &source); err != nil {
		return nil, fmt.Errorf("provider: models.dev catalog: %w", err)
	}
	catalog := &Catalog{
		providers: make(map[string]map[string]ReasoningInfo, len(source)),
		canonical: map[string]ReasoningInfo{},
		byModel:   map[string][]ReasoningInfo{},
	}
	for providerID, provider := range source {
		models := make(map[string]ReasoningInfo, len(provider.Models))
		for modelID, model := range provider.Models {
			info := catalogReasoning(model)
			models[modelID] = info
			if canonical := strings.TrimSpace(model.CanonicalID); canonical != "" {
				catalog.canonical[canonical] = info
			}
			catalog.byModel[modelID] = rememberReasoning(catalog.byModel[modelID], info)
		}
		catalog.providers[providerID] = models
	}
	return catalog, nil
}

// FetchCatalog downloads models.dev, using etag to skip an unchanged body.
// notModified reports a 304, with the previous catalog still current.
func FetchCatalog(ctx context.Context, client *http.Client, url, etag string) (catalog *Catalog, nextETag string, notModified bool, err error) {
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
		return nil, etag, false, fmt.Errorf("provider: models.dev returned %s", resp.Status)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return nil, etag, false, err
	}
	catalog, err = ParseCatalog(body)
	if err != nil {
		return nil, etag, false, err
	}
	return catalog, resp.Header.Get("ETag"), false, nil
}

// Lookup finds a model's reasoning metadata: by provider and model, by a
// provider prefix some gateways put in the model ID, by canonical ID, or by
// a model ID only one catalog entry has.
func (c *Catalog) Lookup(providerID, modelID string) (ReasoningInfo, bool) {
	if c == nil {
		return ReasoningInfo{}, false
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
	return ReasoningInfo{}, false
}

// Enrich fills the reasoning metadata a provider's own list leaves out,
// keeping whatever the provider named itself.
func (c *Catalog) Enrich(providerID string, models []Model) []Model {
	if c == nil {
		return models
	}
	for i := range models {
		info, ok := c.Lookup(providerID, models[i].ID)
		if !ok {
			continue
		}
		if !models[i].Reasoning {
			models[i].Reasoning = info.Supported
		}
		if len(models[i].ReasoningEfforts) == 0 {
			models[i].ReasoningEfforts = info.Efforts
		}
		if !models[i].ReasoningToggle {
			models[i].ReasoningToggle = info.Toggle
		}
		if models[i].ReasoningBudget == nil {
			models[i].ReasoningBudget = info.Budget
		}
	}
	return models
}

// catalogReasoning reads one catalog model's reasoning controls.
func catalogReasoning(model catalogModel) ReasoningInfo {
	raw := model.Reasoning
	if model.Capabilities != nil {
		if capabilities := model.Capabilities.Reasoning; len(capabilities) > 0 && string(capabilities) != "null" {
			raw = capabilities
		}
	}
	spec := reasoningMeta(raw)
	if len(model.ReasoningOptions) > 0 {
		toggle, efforts, budget := catalogOptions(model.ReasoningOptions)
		spec.toggle = spec.toggle || toggle
		if len(spec.efforts) == 0 {
			spec.efforts = efforts
		}
		if spec.budget == nil {
			spec.budget = budget
		}
		spec.supported = spec.supported || toggle || len(efforts) > 0 || budget != nil
	}
	return ReasoningInfo{
		Supported: spec.supported,
		Toggle:    spec.toggle,
		Efforts:   spec.efforts,
		Budget:    spec.budget,
	}
}

// catalogOptions reads models.dev v1's reasoning_options.
func catalogOptions(raw json.RawMessage) (toggle bool, efforts []string, budget *ReasoningBudget) {
	var options []struct {
		Type   string            `json:"type"`
		Values []json.RawMessage `json:"values"`
		Min    *float64          `json:"min"`
		Max    *float64          `json:"max"`
	}
	if err := json.Unmarshal(raw, &options); err != nil {
		return false, nil, nil
	}
	for _, option := range options {
		switch option.Type {
		case "toggle":
			toggle = true
		case "effort":
			for _, value := range option.Values {
				var name string
				if err := json.Unmarshal(value, &name); err == nil {
					efforts = append(efforts, name)
				}
			}
		case "budget_tokens":
			budget = &ReasoningBudget{}
			if option.Min != nil {
				budget.Min = int(*option.Min)
			}
			if option.Max != nil {
				budget.Max = int(*option.Max)
			}
		}
	}
	return toggle, normalizeEfforts(efforts), budget
}

// rememberReasoning keeps one entry per distinct reasoning value, so a model
// ID shared by providers with the same controls is still unambiguous.
func rememberReasoning(list []ReasoningInfo, info ReasoningInfo) []ReasoningInfo {
	for _, existing := range list {
		if sameReasoning(existing, info) {
			return list
		}
	}
	return append(list, info)
}

func sameReasoning(a, b ReasoningInfo) bool {
	if a.Supported != b.Supported || a.Toggle != b.Toggle || len(a.Efforts) != len(b.Efforts) {
		return false
	}
	for i := range a.Efforts {
		if a.Efforts[i] != b.Efforts[i] {
			return false
		}
	}
	if (a.Budget == nil) != (b.Budget == nil) {
		return false
	}
	return a.Budget == nil || *a.Budget == *b.Budget
}
