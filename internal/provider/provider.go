// Package provider describes the model services the app can talk to: their
// endpoints, credentials and model catalogs.
package provider

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
)

// Preset identifies a built-in service the app knows how to reach.
type PresetID string

const (
	OpenAI     PresetID = "openai"
	DeepSeek   PresetID = "deepseek"
	OpenCodeGo PresetID = "opencode-go"
	Custom     PresetID = "custom"
)

// UserAgent names the app to model services.
const UserAgent = "Lingzhu/0.1.0"

// Config is one configured provider: a built-in service or a custom
// OpenAI-compatible endpoint.
type Config struct {
	ID          string
	Preset      PresetID
	Name        string
	BaseURL     string
	ChatPath    string
	ModelsPath  string
	KeyRequired bool
	Models      []Model
}

// Model is one model a provider offers.
type Model struct {
	ID            string `json:"id"`
	Name          string `json:"name,omitempty"`
	ContextWindow int    `json:"context_window,omitempty"`
	MaxOutput     int    `json:"max_output_tokens,omitempty"`
	Tools         bool   `json:"tools,omitempty"`
	Reasoning     bool   `json:"reasoning,omitempty"`
	// ReasoningEfforts are the effort levels the model accepts, in the
	// order its provider lists them. Empty means it reasons without a
	// level to choose.
	ReasoningEfforts []string `json:"reasoning_efforts,omitempty"`
	// ReasoningToggle says the model's reasoning can be switched on and
	// off without naming an effort.
	ReasoningToggle bool `json:"reasoning_toggle,omitempty"`
	// ReasoningBudget is the token range the model's reasoning may use,
	// when its catalog names one.
	ReasoningBudget *ReasoningBudget `json:"reasoning_budget,omitempty"`
	// Disabled keeps the model out of the model pickers while it stays
	// listed with its provider.
	Disabled bool `json:"disabled,omitempty"`
}

// ReasoningBudget is the token range a model's reasoning may use.
type ReasoningBudget struct {
	Min int `json:"min,omitempty"`
	Max int `json:"max,omitempty"`
}

// Ref names a model on a provider.
type Ref struct {
	Provider string `json:"provider"`
	Model    string `json:"model"`
}

// Preset describes a built-in provider's defaults.
type Preset struct {
	ID          PresetID
	Name        string
	BaseURL     string
	ChatPath    string
	ModelsPath  string
	KeyRequired bool
	FilterChat  bool
	Headers     func(sessionID string) map[string]string
}

var presets = []Preset{
	{
		ID:          OpenAI,
		Name:        "OpenAI",
		BaseURL:     "https://api.openai.com/v1",
		ChatPath:    "/chat/completions",
		ModelsPath:  "/models",
		KeyRequired: true,
		FilterChat:  true,
	},
	{
		ID:          DeepSeek,
		Name:        "DeepSeek",
		BaseURL:     "https://api.deepseek.com/v1",
		ChatPath:    "/chat/completions",
		ModelsPath:  "/models",
		KeyRequired: true,
	},
	{
		ID:          OpenCodeGo,
		Name:        "OpenCode Go",
		BaseURL:     "https://opencode.ai/inference/go",
		ChatPath:    "/openai/v1/chat/completions",
		ModelsPath:  "/v1/models",
		KeyRequired: true,
		Headers:     openCodeHeaders,
	},
}

// Presets returns the built-in providers in the order the interface shows
// them.
func Presets() []Preset {
	return append([]Preset(nil), presets...)
}

// PresetByID returns the built-in provider with id.
func PresetByID(id PresetID) (Preset, bool) {
	for _, p := range presets {
		if p.ID == id {
			return p, true
		}
	}
	if id == Custom {
		return Preset{ID: Custom, Name: "", ChatPath: "/chat/completions", ModelsPath: "/models"}, true
	}
	return Preset{}, false
}

// NewCustomID returns an id for a new custom provider.
func NewCustomID() string {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "custom"
	}
	return "custom-" + hex.EncodeToString(b[:])
}

// ChatURL is where chat requests go, or empty when the provider has no base
// URL. It is the one place the chat path is assembled.
func (c Config) ChatURL() string {
	base := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if base == "" {
		return ""
	}
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	path := c.ChatPath
	if path == "" {
		path = "/chat/completions"
	}
	return base + slash(path)
}

// ModelsURL is where the model list comes from, or empty when the provider
// has no model list.
func (c Config) ModelsURL() string {
	base := strings.TrimRight(strings.TrimSpace(c.BaseURL), "/")
	if base == "" || c.ModelsPath == "" {
		return ""
	}
	base = strings.TrimSuffix(base, "/chat/completions")
	return base + slash(c.ModelsPath)
}

// Headers are the extra request headers the provider needs.
func (c Config) Headers(sessionID string) map[string]string {
	p, ok := PresetByID(c.Preset)
	if !ok || p.Headers == nil {
		return nil
	}
	return p.Headers(sessionID)
}

// openCodeHeaders identifies Lingzhu and keeps one routing session per
// conversation, as OpenCode Go asks clients to.
func openCodeHeaders(sessionID string) map[string]string {
	h := map[string]string{
		"User-Agent":        UserAgent,
		"x-opencode-client": "lingzhu",
	}
	if sessionID != "" {
		h["x-opencode-session"] = sessionID
	}
	return h
}

// slash puts one leading slash on path.
func slash(path string) string {
	if strings.HasPrefix(path, "/") {
		return path
	}
	return "/" + path
}
