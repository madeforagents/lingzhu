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
	if models[1].ID != "o3" || !models[1].Reasoning {
		t.Errorf("second model %+v", models[1])
	}
	if models[0].MaxOutput == 0 {
		t.Error("no default max output")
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
