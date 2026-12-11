// Package llm talks to OpenAI-compatible chat completion APIs, streaming replies as they come.
package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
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
	// Preset is the provider the client talks to, which decides how its reasoning setting is spelled.
	Preset provider.PresetID
	// HTTP is the client requests go through; nil uses http.DefaultClient.
	HTTP *http.Client
	// IdleTimeout ends a stream that stops sending events for this long, so a silent connection does not wait until the user stops it. Zero uses the default.
	IdleTimeout time.Duration
}

// defaultIdleTimeout is how long a stream may stay silent before it is treated as stalled.
const defaultIdleTimeout = 3 * time.Minute

// ErrorKind is where a model request failed.
type ErrorKind uint8

const (
	// ErrStatus is a reply with an HTTP status other than 2xx.
	ErrStatus ErrorKind = iota
	// ErrParse is a server event that is not JSON.
	ErrParse
	// ErrServer is an error event from the service.
	ErrServer
	// ErrRead is a failure reading the stream.
	ErrRead
	// ErrIdle is a stream that went silent for too long.
	ErrIdle
)

// Error is a failed model request, with what the interface needs to say it in its own language. Its Error method is the English form.
type Error struct {
	Kind ErrorKind
	// Status is the HTTP status, as "401 Unauthorized".
	Status string
	// Body is what the service sent with a failed status.
	Body string
	// Message is what a service's error event said.
	Message string
	// Err is the underlying failure, for parse and read errors.
	Err error
	// Overflow marks a request the service refused because it is larger than the model's context window.
	Overflow bool
}

// Is reports the context overflow sentinel for a request the service refused as too long.
func (e *Error) Is(target error) bool {
	return e.Overflow && target == agent.ErrContextOverflow
}

func (e *Error) Error() string {
	switch e.Kind {
	case ErrStatus:
		return fmt.Sprintf("model service returned %s: %s", e.Status, e.Body)
	case ErrParse:
		return fmt.Sprintf("could not parse the model reply: %v", e.Err)
	case ErrServer:
		return fmt.Sprintf("model service error: %s", e.Message)
	case ErrIdle:
		return fmt.Sprintf("the model stopped sending: %v", e.Err)
	default:
		return fmt.Sprintf("could not read the model reply: %v", e.Err)
	}
}

// New makes a client for the provider at cfg.
func New(cfg provider.Config, model, key string) *Client {
	return &Client{
		BaseURL: cfg.BaseURL, ChatPath: cfg.ChatPath, Model: model, APIKey: key,
		ProviderID: cfg.ID, Preset: cfg.Preset,
	}
}

type chatRequest struct {
	Model           string        `json:"model"`
	Messages        []chatMessage `json:"messages"`
	Stream          bool          `json:"stream"`
	Tools           []chatTool    `json:"tools,omitempty"`
	ReasoningEffort string        `json:"reasoning_effort,omitempty"`
	Thinking        *chatThinking `json:"thinking,omitempty"`
}

type chatThinking struct {
	Type string `json:"type"`
}

type chatMessage struct {
	Role             string          `json:"role"`
	Content          json.RawMessage `json:"content"`
	ToolCalls        []chatToolCall  `json:"tool_calls,omitempty"`
	ToolCallID       string          `json:"tool_call_id,omitempty"`
	ReasoningContent string          `json:"reasoning_content,omitempty"`
	Reasoning        string          `json:"reasoning,omitempty"`
	ReasoningText    string          `json:"reasoning_text,omitempty"`
	ReasoningDetails json.RawMessage `json:"reasoning_details,omitempty"`
	ReasoningOpaque  string          `json:"reasoning_opaque,omitempty"`
}

// chatContentPart is one text or image piece of a message's content array.
type chatContentPart struct {
	Type     string `json:"type"`
	Text     string `json:"text,omitempty"`
	ImageURL *struct {
		URL string `json:"url"`
	} `json:"image_url,omitempty"`
}

type chatTool struct {
	Type     string           `json:"type"`
	Function chatToolFunction `json:"function"`
}

type chatToolFunction struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Parameters  any    `json:"parameters"`
}

type chatToolCall struct {
	ID       string           `json:"id"`
	Type     string           `json:"type"`
	Function chatCallFunction `json:"function"`
}

type chatCallFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// chatContent renders a message's content: plain text, or a parts array when it carries pictures.
func chatContent(m agent.Message) json.RawMessage {
	images := append([]string(nil), m.Images...)
	if m.Role == agent.RoleUser {
		for _, part := range m.Parts {
			if part.Type == agent.PartImage && part.Image != "" {
				images = append(images, part.Image)
			}
		}
	}
	if len(images) == 0 {
		data, _ := json.Marshal(m.Text)
		return data
	}
	parts := make([]chatContentPart, 0, len(images)+1)
	if m.Text != "" {
		parts = append(parts, chatContentPart{Type: "text", Text: m.Text})
	}
	for _, image := range images {
		part := chatContentPart{Type: "image_url"}
		part.ImageURL = &struct {
			URL string `json:"url"`
		}{URL: image}
		parts = append(parts, part)
	}
	data, _ := json.Marshal(parts)
	return data
}

// Stream sends messages and the tools the model may call, then streams its reply and tool calls.
func (c *Client) Stream(ctx context.Context, messages []agent.Message, tools []agent.ToolDef) (<-chan agent.Chunk, error) {
	body := chatRequest{Model: c.Model, Stream: true, ReasoningEffort: c.ReasoningEffort}
	if c.Preset == provider.DeepSeek && body.ReasoningEffort != "" {
		if body.ReasoningEffort == "none" {
			body.ReasoningEffort = ""
			body.Thinking = &chatThinking{Type: "disabled"}
		} else {
			body.Thinking = &chatThinking{Type: "enabled"}
		}
	}
	for _, m := range messages {
		role := "user"
		switch m.Role {
		case agent.RoleAssistant:
			role = "assistant"
		case agent.RoleSystem, agent.RoleNotice:
			role = "system"
		case agent.RoleTool:
			role = "tool"
		}
		message := chatMessage{Role: role, Content: chatContent(m), ToolCallID: m.ToolCallID}
		for _, call := range m.ToolCalls {
			message.ToolCalls = append(message.ToolCalls, chatToolCall{
				ID:       call.ID,
				Type:     "function",
				Function: chatCallFunction{Name: call.Name, Arguments: call.Arguments},
			})
		}
		if role == "assistant" {
			applyReasoning(&message, m, c.ProviderID)
		}
		body.Messages = append(body.Messages, message)
	}
	for _, tool := range tools {
		item := chatTool{Type: "function"}
		item.Function.Name = tool.Name
		item.Function.Description = tool.Description
		if len(tool.Parameters) > 0 {
			if err := json.Unmarshal(tool.Parameters, &item.Function.Parameters); err != nil {
				return nil, fmt.Errorf("tool %s schema: %w", tool.Name, err)
			}
		}
		body.Tools = append(body.Tools, item)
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
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		defer resp.Body.Close()
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		body := strings.TrimSpace(string(msg))
		return nil, &Error{Kind: ErrStatus, Status: resp.Status, Body: body, Overflow: contextOverflow(resp.StatusCode, body)}
	}
	ch := make(chan agent.Chunk)
	go func() {
		body := newIdleBody(resp.Body, c.idleTimeout())
		defer body.Close()
		defer close(ch)
		var (
			responseID, responseModel string
			nativeField               string
			nativeDetails             []json.RawMessage
			nativeOpaque              string
		)
		defer func() {
			if nativeField == "" && len(nativeDetails) == 0 && nativeOpaque == "" {
				return
			}
			native := &agent.ReasoningNative{Field: nativeField, Opaque: nativeOpaque}
			if len(nativeDetails) > 0 {
				if encoded, err := json.Marshal(nativeDetails); err == nil {
					native.Details = encoded
				}
			}
			send(ctx, ch, agent.Chunk{Response: &agent.ResponseMeta{Native: native}})
		}()
		scanner := bufio.NewScanner(body)
		scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, ":") {
				continue
			}
			payload, ok := strings.CutPrefix(line, "data:")
			if !ok {
				continue
			}
			payload = strings.TrimSpace(payload)
			if payload == "[DONE]" {
				return
			}
			var event struct {
				ID      string        `json:"id"`
				Model   string        `json:"model"`
				Created int64         `json:"created"`
				Usage   *usagePayload `json:"usage"`
				Choices []struct {
					FinishReason string        `json:"finish_reason"`
					Usage        *usagePayload `json:"usage"`
					Delta        struct {
						Content          string          `json:"content"`
						ReasoningContent json.RawMessage `json:"reasoning_content"`
						Reasoning        json.RawMessage `json:"reasoning"`
						ReasoningText    json.RawMessage `json:"reasoning_text"`
						ReasoningDetails json.RawMessage `json:"reasoning_details"`
						ReasoningOpaque  string          `json:"reasoning_opaque"`
						ToolCalls        []struct {
							Index    int    `json:"index"`
							ID       string `json:"id"`
							Type     string `json:"type"`
							Function struct {
								Name      string `json:"name"`
								Arguments string `json:"arguments"`
							} `json:"function"`
						} `json:"tool_calls"`
					} `json:"delta"`
				} `json:"choices"`
				Error *struct {
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.Unmarshal([]byte(payload), &event); err != nil {
				send(ctx, ch, agent.Chunk{Err: &Error{Kind: ErrParse, Err: err}})
				return
			}
			if event.Error != nil {
				send(ctx, ch, agent.Chunk{Err: &Error{Kind: ErrServer, Message: event.Error.Message, Overflow: contextOverflowText(event.Error.Message)}})
				return
			}
			var response *agent.ResponseMeta
			if event.ID != "" && event.ID != responseID {
				responseID = event.ID
				response = &agent.ResponseMeta{ID: event.ID}
			}
			if event.Model != "" && event.Model != responseModel {
				responseModel = event.Model
				if response == nil {
					response = &agent.ResponseMeta{}
				}
				response.Model = event.Model
			}
			if event.Usage != nil {
				if response == nil {
					response = &agent.ResponseMeta{}
				}
				response.Tokens = tokenUsage(event.Usage)
			}
			for _, choice := range event.Choices {
				if choice.FinishReason != "" {
					if response == nil {
						response = &agent.ResponseMeta{}
					}
					response.Finish = finishReason(choice.FinishReason)
					response.RawFinish = choice.FinishReason
				}
				if choice.Usage != nil {
					if response == nil {
						response = &agent.ResponseMeta{}
					}
					response.Tokens = tokenUsage(choice.Usage)
				}
			}
			if response != nil {
				send(ctx, ch, agent.Chunk{Response: response})
			}
			for _, choice := range event.Choices {
				if choice.Delta.ReasoningOpaque != "" {
					nativeOpaque = choice.Delta.ReasoningOpaque
				}
				if len(choice.Delta.ReasoningDetails) > 0 {
					nativeDetails = mergeReasoningDetails(nativeDetails, choice.Delta.ReasoningDetails)
				}
				reasoning, field := reasoningDelta(
					choice.Delta.ReasoningContent,
					choice.Delta.Reasoning,
					choice.Delta.ReasoningText,
					choice.Delta.ReasoningDetails,
				)
				if field != "" && nativeField == "" {
					nativeField = field
				}
				if reasoning != "" {
					send(ctx, ch, agent.Chunk{Reasoning: reasoning})
				}
				if choice.Delta.Content != "" {
					send(ctx, ch, agent.Chunk{Text: choice.Delta.Content})
				}
				for _, call := range choice.Delta.ToolCalls {
					send(ctx, ch, agent.Chunk{ToolCall: &agent.ToolCallDelta{
						Index:     call.Index,
						ID:        call.ID,
						Name:      call.Function.Name,
						Arguments: call.Function.Arguments,
					}})
				}
			}
		}
		if err := scanner.Err(); err != nil && ctx.Err() == nil {
			if body.Idle() {
				send(ctx, ch, agent.Chunk{Err: &Error{Kind: ErrIdle, Err: err}})
				return
			}
			send(ctx, ch, agent.Chunk{Err: &Error{Kind: ErrRead, Err: err}})
		}
	}()
	return ch, nil
}

// idleTimeout is how long this client lets a stream stay silent.
func (c *Client) idleTimeout() time.Duration {
	if c.IdleTimeout > 0 {
		return c.IdleTimeout
	}
	return defaultIdleTimeout
}

// idleBody closes a response body that stops sending for too long, so a stalled stream ends instead of waiting for the user to stop it.
type idleBody struct {
	io.ReadCloser
	timeout time.Duration
	timer   *time.Timer
	stalled atomic.Bool
}

// newIdleBody closes body when reads stall, unblocking the read that waits on it.
func newIdleBody(body io.ReadCloser, timeout time.Duration) *idleBody {
	b := &idleBody{ReadCloser: body, timeout: timeout}
	b.timer = time.AfterFunc(timeout, func() {
		b.stalled.Store(true)
		_ = body.Close()
	})
	return b
}

func (b *idleBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.timer.Reset(b.timeout)
	}
	return n, err
}

func (b *idleBody) Close() error {
	b.timer.Stop()
	return b.ReadCloser.Close()
}

// Idle reports whether the timeout closed the body.
func (b *idleBody) Idle() bool {
	return b.stalled.Load()
}

// usagePayload is what OpenAI-compatible providers report for token counts, in the names they use. A provider sends one or two of each pair.
type usagePayload struct {
	PromptTokens             int `json:"prompt_tokens"`
	CompletionTokens         int `json:"completion_tokens"`
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	ReasoningTokens          int `json:"reasoning_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheWriteInputTokens    int `json:"cache_write_input_tokens"`
	PromptCacheHitTokens     int `json:"prompt_cache_hit_tokens"`
	PromptCacheMissTokens    int `json:"prompt_cache_miss_tokens"`
	CachedTokens             int `json:"cached_tokens"`
	PromptTokensDetails      *struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	CompletionTokensDetails *struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
}

// tokenUsage maps a provider's usage object to the counts the app keeps.
func tokenUsage(raw *usagePayload) *agent.TokenUsage {
	if raw == nil {
		return nil
	}
	usage := &agent.TokenUsage{
		Input:  firstCount(raw.PromptTokens, raw.InputTokens),
		Output: firstCount(raw.CompletionTokens, raw.OutputTokens),
	}
	if usage.Input == 0 {
		usage.Input = raw.PromptCacheHitTokens + raw.PromptCacheMissTokens
	}
	usage.Reasoning = raw.ReasoningTokens
	if raw.CompletionTokensDetails != nil && raw.CompletionTokensDetails.ReasoningTokens != 0 {
		usage.Reasoning = raw.CompletionTokensDetails.ReasoningTokens
	}
	usage.CacheRead = firstCount(raw.CacheReadInputTokens, raw.PromptCacheHitTokens, raw.CachedTokens)
	if raw.PromptTokensDetails != nil && raw.PromptTokensDetails.CachedTokens != 0 {
		usage.CacheRead = raw.PromptTokensDetails.CachedTokens
	}
	usage.CacheWrite = firstCount(raw.CacheCreationInputTokens, raw.CacheWriteInputTokens)
	return usage
}

// firstCount returns the first non-zero count.
func firstCount(counts ...int) int {
	for _, count := range counts {
		if count != 0 {
			return count
		}
	}
	return 0
}

// contextOverflow reports a failed status that refused the request for exceeding the context window.
func contextOverflow(status int, body string) bool {
	if status != http.StatusBadRequest && status != http.StatusRequestEntityTooLarge && status != http.StatusUnprocessableEntity {
		return false
	}
	return contextOverflowText(body)
}

// contextOverflowText recognizes the messages providers use for a request longer than the context window.
func contextOverflowText(text string) bool {
	lower := strings.ToLower(text)
	for _, phrase := range []string{
		"context_length_exceeded",
		"maximum context length",
		"context window",
		"prompt is too long",
		"input is too long",
		"too many tokens in",
		"exceeds the maximum number of tokens",
		"reduce the length of the messages",
	} {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

// finishReason maps a provider's finish reason to the names the app keeps.
func finishReason(raw string) string {
	switch raw {
	case "stop":
		return "stop"
	case "length":
		return "length"
	case "tool_calls", "function_call", "tool-call", "tool-calls":
		return "tool-calls"
	case "content_filter", "content-filter":
		return "content-filter"
	case "error":
		return "error"
	default:
		return "unknown"
	}
}

// MessageError describes a failed request for a message's metadata.
func (e *Error) MessageError() agent.MessageError {
	kind := "error"
	switch e.Kind {
	case ErrStatus:
		kind = "status"
	case ErrParse:
		kind = "parse"
	case ErrServer:
		kind = "server"
	case ErrRead:
		kind = "read"
	case ErrIdle:
		kind = "idle"
	}
	message := e.Message
	if message == "" && e.Err != nil {
		message = e.Err.Error()
	}
	return agent.MessageError{Kind: kind, Status: e.Status, Body: e.Body, Message: message}
}

// reasoningText reads the reasoning a provider streams, in the shapes providers use: a string, an object's text or content, or a list of those.
func reasoningText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var object struct {
		Content string `json:"content"`
		Text    string `json:"text"`
		Summary string `json:"summary"`
	}
	if json.Unmarshal(raw, &object) == nil {
		if object.Content != "" {
			return object.Content
		}
		if object.Text != "" {
			return object.Text
		}
		return object.Summary
	}
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) == nil {
		var b strings.Builder
		for _, item := range list {
			b.WriteString(reasoningText(item))
		}
		return b.String()
	}
	return ""
}

// endpoint is BaseURL with the chat completions path.
func (c *Client) endpoint() string {
	return provider.Config{BaseURL: c.BaseURL, ChatPath: c.ChatPath}.ChatURL()
}

// send sends chunk unless the request was canceled first.
func send(ctx context.Context, ch chan<- agent.Chunk, chunk agent.Chunk) {
	select {
	case ch <- chunk:
	case <-ctx.Done():
	}
}
