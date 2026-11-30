package provider

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// presetConfig is a preset's defaults as a configured provider, as the app's
// settings form builds one.
func presetConfig(t *testing.T, id PresetID) Config {
	t.Helper()
	preset, ok := PresetByID(id)
	if !ok {
		t.Fatalf("no %q preset", id)
	}
	return Config{
		ID:          string(preset.ID),
		Preset:      preset.ID,
		Name:        preset.Name,
		BaseURL:     preset.BaseURL,
		ChatPath:    preset.ChatPath,
		ModelsPath:  preset.ModelsPath,
		KeyRequired: preset.KeyRequired,
	}
}

// Built-in providers build the endpoints the services expect.
func TestPresetURLs(t *testing.T) {
	cfg := presetConfig(t, OpenCodeGo)
	if got := cfg.ChatURL(); got != "https://opencode.ai/inference/go/openai/v1/chat/completions" {
		t.Errorf("chat URL %q", got)
	}
	if got := cfg.ModelsURL(); got != "https://opencode.ai/inference/go/v1/models" {
		t.Errorf("models URL %q", got)
	}
	if got := cfg.Headers("ses_1")["x-opencode-session"]; got != "ses_1" {
		t.Errorf("session header %q", got)
	}
}

// A custom base URL may already be the full chat endpoint.
func TestCustomURLs(t *testing.T) {
	cfg := Config{
		Preset:     Custom,
		BaseURL:    "http://127.0.0.1:8080/v1/chat/completions",
		ChatPath:   "/chat/completions",
		ModelsPath: "/models",
	}
	if got := cfg.ChatURL(); got != "http://127.0.0.1:8080/v1/chat/completions" {
		t.Errorf("chat URL %q", got)
	}
	if got := cfg.ModelsURL(); got != "http://127.0.0.1:8080/v1/models" {
		t.Errorf("models URL %q", got)
	}
}

// OpenAI's list filters embeddings and fills the model's defaults.
func TestListOpenAI(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer key" {
			t.Errorf("authorization %q", got)
		}
		io.WriteString(w, `{"data":[
			{"id":"gpt-chat","context_window":64000},
			{"id":"text-embedding-3-small"},
			{"id":"o3","reasoning":true}
		]}`)
	}))
	defer srv.Close()
	cfg := presetConfig(t, OpenAI)
	cfg.BaseURL = srv.URL
	models, err := (Lister{HTTP: srv.Client()}).List(context.Background(), cfg, "key")
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 2 {
		t.Fatalf("models %+v", models)
	}
	if models[0].ID != "gpt-chat" || models[0].ContextWindow != 64000 || !models[0].Tools {
		t.Errorf("first model %+v", models[0])
	}
	if models[1].ID != "o3" || len(models[1].ReasoningEfforts) != 0 {
		t.Errorf("second model %+v", models[1])
	}
	if models[0].MaxOutput == 0 {
		t.Error("no default max output")
	}
}

// The catalog's effort list is kept, and a toggle-only model offers no
// level to choose.
func TestListReasoningEfforts(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"data":[
			{"id":"a","capabilities":{"reasoning":{"supported":true,"effort":["low","high","max"],"budget":{"min":1024,"max":32768}}}},
			{"id":"b","capabilities":{"reasoning":{"supported":true,"toggle":true}}},
			{"id":"c","capabilities":{"reasoning":{"supported":false}}}
		]}`)
	}))
	defer srv.Close()
	cfg := Config{Preset: Custom, BaseURL: srv.URL, ModelsPath: "/models"}
	models, err := (Lister{HTTP: srv.Client()}).List(context.Background(), cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 3 {
		t.Fatalf("models %+v", models)
	}
	if len(models[0].ReasoningEfforts) != 3 ||
		models[0].ReasoningEfforts[0] != "low" || models[0].ReasoningEfforts[2] != "max" {
		t.Errorf("effort model %+v", models[0])
	}
	if len(models[1].ReasoningEfforts) != 0 {
		t.Errorf("toggle model %+v", models[1])
	}
	if len(models[2].ReasoningEfforts) != 0 {
		t.Errorf("plain model %+v", models[2])
	}
}

// Level lists beside reasoning, as Magpie returns them, are kept as is. An
// empty list means the model offers no level, so none is invented.
func TestListReasoningLevelFields(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"data":[
			{"id":"a","reasoning":true,"reasoning_levels":["low","high","max"],"supported_reasoning_levels":[{"effort":"low"},{"effort":"high"},{"effort":"max"}]},
			{"id":"b","reasoning":true,"reasoning_levels":[],"supported_reasoning_levels":[]},
			{"id":"c","reasoning":true,"supported_reasoning_levels":[{"effort":"none"},{"effort":"xhigh"}]},
			{"id":"d","reasoning_options":[{"type":"effort","values":["low","medium"]}]},
			{"id":"e","capabilities":{"reasoning":{"supported":true,"effort":["low"]}},"reasoning_levels":[]}
		]}`)
	}))
	defer srv.Close()
	cfg := Config{Preset: Custom, BaseURL: srv.URL, ModelsPath: "/models"}
	models, err := (Lister{HTTP: srv.Client()}).List(context.Background(), cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 5 {
		t.Fatalf("models %+v", models)
	}
	if len(models[0].ReasoningEfforts) != 3 ||
		models[0].ReasoningEfforts[1] != "high" || models[0].ReasoningEfforts[2] != "max" {
		t.Errorf("level list %+v", models[0])
	}
	if len(models[1].ReasoningEfforts) != 0 {
		t.Errorf("empty level list %+v", models[1])
	}
	if len(models[2].ReasoningEfforts) != 2 ||
		models[2].ReasoningEfforts[0] != "none" || models[2].ReasoningEfforts[1] != "xhigh" {
		t.Errorf("supported levels %+v", models[2])
	}
	if len(models[3].ReasoningEfforts) != 2 ||
		models[3].ReasoningEfforts[0] != "low" || models[3].ReasoningEfforts[1] != "medium" {
		t.Errorf("reasoning options %+v", models[3])
	}
	if len(models[4].ReasoningEfforts) != 1 || models[4].ReasoningEfforts[0] != "low" {
		t.Errorf("catalog efforts with an empty level list %+v", models[4])
	}
}

// A bare array and a status error are both understood.
func TestListForms(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/bad") {
			w.WriteHeader(http.StatusUnauthorized)
			io.WriteString(w, "no key")
			return
		}
		io.WriteString(w, `[{"id":"local-model"}]`)
	}))
	defer srv.Close()

	cfg := Config{
		Preset:     Custom,
		BaseURL:    srv.URL,
		ModelsPath: "/models",
	}
	models, err := (Lister{HTTP: srv.Client()}).List(context.Background(), cfg, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(models) != 1 || models[0].ID != "local-model" {
		t.Errorf("models %+v", models)
	}
	if !models[0].Tools {
		t.Error("a custom model should default to tools")
	}

	cfg.ModelsPath = "/bad"
	_, err = (Lister{HTTP: srv.Client()}).List(context.Background(), cfg, "")
	var status *StatusError
	if !errors.As(err, &status) || status.Status != http.StatusUnauthorized {
		t.Fatalf("error %v", err)
	}
}
