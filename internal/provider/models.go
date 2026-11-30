package provider

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
)

// Lister reads a provider's model catalog.
type Lister struct {
	// HTTP is the client requests go through; nil uses http.DefaultClient.
	HTTP *http.Client
}

// StatusError is a model list the service refused.
type StatusError struct {
	Status int
	Body   string
}

func (e *StatusError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("model service returned %d", e.Status)
	}
	return fmt.Sprintf("model service returned %d: %s", e.Status, e.Body)
}

// List reads the models the provider offers.
func (l Lister) List(ctx context.Context, cfg Config, key string) ([]Model, error) {
	url := cfg.ModelsURL()
	if url == "" {
		return nil, errors.New("provider: no model list URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", UserAgent)
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	client := l.HTTP
	if client == nil {
		client = http.DefaultClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, &StatusError{Status: resp.StatusCode, Body: strings.TrimSpace(string(body))}
	}
	models, err := decodeModels(body)
	if err != nil {
		return nil, err
	}
	p, _ := PresetByID(cfg.Preset)
	out := make([]Model, 0, len(models))
	for _, m := range models {
		if m.ID == "" {
			continue
		}
		if p.FilterChat && !isChatModel(m.ID) {
			continue
		}
		out = append(out, withDefaults(cfg, m))
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].ID) < strings.ToLower(out[j].ID)
	})
	return out, nil
}

type wireModel struct {
	ID                       string          `json:"id"`
	Name                     string          `json:"name"`
	DisplayName              string          `json:"display_name"`
	ContextWindow            int             `json:"context_window"`
	ContextLength            int             `json:"context_length"`
	MaxOutput                int             `json:"max_output_tokens"`
	MaxTokens                int             `json:"max_tokens"`
	Tools                    *bool           `json:"tools"`
	ToolCall                 *bool           `json:"tool_call"`
	Reasoning                json.RawMessage `json:"reasoning"`
	ReasoningLevels          json.RawMessage `json:"reasoning_levels"`
	ReasoningEfforts         json.RawMessage `json:"reasoning_efforts"`
	ReasoningOptions         json.RawMessage `json:"reasoning_options"`
	SupportedReasoningLevels json.RawMessage `json:"supported_reasoning_levels"`
	Capabilities             *struct {
		Reasoning json.RawMessage `json:"reasoning"`
	} `json:"capabilities"`
}

type wireList struct {
	Data   []wireModel `json:"data"`
	Models []wireModel `json:"models"`
}

// decodeModels reads the OpenAI list shape, a bare array, or a {"models":[]}
// list some gateways use.
func decodeModels(body []byte) ([]wireModel, error) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil, errors.New("empty model list")
	}
	if strings.HasPrefix(trimmed, "[") {
		var models []wireModel
		if err := json.Unmarshal(body, &models); err != nil {
			return nil, err
		}
		return models, nil
	}
	var list wireList
	if err := json.Unmarshal(body, &list); err != nil {
		return nil, err
	}
	if len(list.Data) > 0 {
		return list.Data, nil
	}
	return list.Models, nil
}

// withDefaults fills what a model list often leaves out.
func withDefaults(cfg Config, m wireModel) Model {
	out := Model{
		ID:            m.ID,
		Name:          firstNonEmpty(m.DisplayName, m.Name, m.ID),
		ContextWindow: firstNonZero(m.ContextWindow, m.ContextLength),
		MaxOutput:     firstNonZero(m.MaxOutput, m.MaxTokens),
		Tools:         true,
	}
	if m.Tools != nil {
		out.Tools = *m.Tools
	} else if m.ToolCall != nil {
		out.Tools = *m.ToolCall
	}
	reasoning := modelReasoning(m)
	out.Reasoning = reasoning.supported
	out.ReasoningEfforts = reasoning.efforts
	out.ReasoningToggle = reasoning.toggle
	out.ReasoningBudget = reasoning.budget
	if out.ContextWindow == 0 {
		out.ContextWindow = defaultContext(cfg.Preset)
	}
	if out.MaxOutput == 0 {
		out.MaxOutput = defaultOutput(cfg.Preset)
	}
	return out
}

func defaultContext(p PresetID) int {
	switch p {
	case OpenAI, DeepSeek:
		return 128000
	case OpenCodeGo:
		return 200000
	default:
		return 32768
	}
}

func defaultOutput(p PresetID) int {
	switch p {
	case OpenAI:
		return 16384
	case DeepSeek:
		return 8192
	case OpenCodeGo:
		return 32768
	default:
		return 4096
	}
}

// NewModel makes a model with the preset's conservative defaults, for a
// model the provider's list did not include.
func NewModel(preset PresetID, id string) Model {
	return Model{
		ID:            id,
		Name:          id,
		ContextWindow: defaultContext(preset),
		MaxOutput:     defaultOutput(preset),
		Tools:         true,
	}
}

// isChatModel filters embeddings, images and speech out of OpenAI's full
// model list.
func isChatModel(id string) bool {
	l := strings.ToLower(id)
	for _, word := range []string{
		"embedding", "whisper", "tts", "dall-e", "moderation",
		"image", "audio", "realtime", "transcribe", "sora", "instruct",
	} {
		if strings.Contains(l, word) {
			return false
		}
	}
	return true
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func firstNonZero(values ...int) int {
	for _, value := range values {
		if value != 0 {
			return value
		}
	}
	return 0
}
