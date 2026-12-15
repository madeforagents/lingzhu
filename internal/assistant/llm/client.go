// Package llm talks to OpenAI-compatible chat completion APIs, streaming replies as they come.
package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
)

// Client is an OpenAI-compatible chat completion endpoint.
type Client struct {
	BaseURL    string
	ChatPath   string
	Model      string
	APIKey     string
	ProviderID string
	// Headers are sent with each request, such as a provider's session routing header.
	Headers map[string]string
	// ReasoningEffort asks a reasoning model to think this hard, naming a level the model accepts. Empty leaves the model's default.
	ReasoningEffort string
	// MaxOutput bounds the reply's length, as the model's catalog or preset reports it. Zero leaves the provider's default.
	MaxOutput int
	// Preset is the provider the client talks to, which decides how its reasoning setting is spelled.
	Preset provider.PresetID
	// HTTP is the client requests go through; nil uses http.DefaultClient.
	HTTP *http.Client
	// IdleTimeout ends a stream that stops sending events for this long, so a silent connection does not wait until the user stops it. Zero uses the default.
	IdleTimeout time.Duration

	compatMu        sync.Mutex
	noStreamOptions bool
	noReasoning     bool
	// maxOutputStyle is the output-limit field this endpoint takes: max_tokens, max_completion_tokens, or none.
	maxOutputStyle int
}

// New makes a client for the provider at cfg.
func New(cfg provider.Config, model, key string) *Client {
	c := &Client{
		BaseURL: cfg.BaseURL, ChatPath: cfg.ChatPath, Model: model, APIKey: key,
		ProviderID: cfg.ID, Preset: cfg.Preset,
	}
	c.loadCompat()
	return c
}

// Stream sends messages and the tools the model may call, then streams its reply and tool calls.
func (c *Client) Stream(ctx context.Context, messages []agent.Message, tools []agent.ToolDef) (<-chan agent.Chunk, error) {
	base, err := c.requestBody(messages, tools)
	if err != nil {
		return nil, err
	}
	c.compatMu.Lock()
	includeUsage := !c.noStreamOptions
	includeReasoning := (base.ReasoningEffort != "" || base.Thinking != nil) && !c.noReasoning
	maxOutputStyle := c.maxOutputStyle
	c.compatMu.Unlock()
	for {
		body := base
		if includeUsage {
			body.StreamOptions = &chatStreamOptions{IncludeUsage: true}
		}
		if !includeReasoning {
			body.ReasoningEffort = ""
			body.Thinking = nil
		}
		if c.MaxOutput > 0 {
			switch maxOutputStyle {
			case maxOutputCompletionTokens:
				body.MaxCompletionTokens = c.MaxOutput
			case maxOutputNone:
			default:
				body.MaxTokens = c.MaxOutput
			}
		}
		data, err := json.Marshal(body)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint(), bytes.NewReader(data))
		if err != nil {
			return nil, err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "text/event-stream")
		if req.Header.Get("User-Agent") == "" {
			req.Header.Set("User-Agent", provider.UserAgent)
		}
		for name, value := range c.Headers {
			req.Header.Set(name, value)
		}
		if c.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.APIKey)
		}
		client := c.HTTP
		if client == nil {
			client = http.DefaultClient
		}
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, &Error{Kind: ErrRead, Err: err}
		}
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			resp.Body.Close()
			text := strings.TrimSpace(string(msg))
			if includeUsage && unsupportedField(resp.StatusCode, text, "stream_options", "stream options") {
				includeUsage = false
				c.compatMu.Lock()
				c.noStreamOptions = true
				c.compatMu.Unlock()
				c.saveCompat()
				continue
			}
			if includeReasoning && unsupportedField(resp.StatusCode, text, "reasoning_effort", "reasoning", "thinking") {
				includeReasoning = false
				c.compatMu.Lock()
				c.noReasoning = true
				c.compatMu.Unlock()
				c.saveCompat()
				continue
			}
			if c.MaxOutput > 0 && maxOutputStyle != maxOutputNone && unsupportedField(resp.StatusCode, text, "max_tokens", "max_completion_tokens") {
				if maxOutputStyle == maxOutputTokens {
					maxOutputStyle = maxOutputCompletionTokens
				} else {
					maxOutputStyle = maxOutputNone
				}
				c.compatMu.Lock()
				c.maxOutputStyle = maxOutputStyle
				c.compatMu.Unlock()
				c.saveCompat()
				continue
			}
			return nil, &Error{
				Kind:       ErrStatus,
				Status:     resp.Status,
				StatusCode: resp.StatusCode,
				Body:       text,
				Overflow:   contextOverflow(resp.StatusCode, text),
				MediaLimit: mediaLimit(resp.StatusCode, text),
				RetryAfter: parseRetryAfter(resp.Header.Get("Retry-After")),
			}
		}
		return c.streamResponse(ctx, resp), nil
	}
}

// endpoint is BaseURL with the chat completions path.
func (c *Client) endpoint() string {
	return provider.Config{BaseURL: c.BaseURL, ChatPath: c.ChatPath}.ChatURL()
}
