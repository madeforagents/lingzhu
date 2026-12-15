// Package llm talks to OpenAI-compatible chat completion APIs, streaming replies as they come.
package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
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

// The fields a provider may use for a reply's output limit, and none when it rejects both.
const (
	maxOutputTokens = iota
	maxOutputCompletionTokens
	maxOutputNone
)

// compatState is what an endpoint has accepted so far, shared by the clients each turn makes.
type compatState struct {
	noStreamOptions bool
	noReasoning     bool
	maxOutputStyle  int
}

// endpointCompat remembers each endpoint's fallbacks across turns.
var endpointCompat sync.Map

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
	// StatusCode is the numeric HTTP status.
	StatusCode int
	// Body is what the service sent with a failed status.
	Body string
	// Message is what a service's error event said.
	Message string
	// Err is the underlying failure, for parse and read errors.
	Err error
	// Overflow marks a request the service refused because it is larger than the model's context window.
	Overflow bool
	// MediaLimit marks a request the service refused for too many or too large pictures.
	MediaLimit bool
	// RetryAfter is how long the service asked the client to wait before retrying.
	RetryAfter time.Duration
}

// Is reports the overflow and media limit sentinels for refused requests.
func (e *Error) Is(target error) bool {
	if e.Overflow && target == agent.ErrContextOverflow {
		return true
	}
	return e.MediaLimit && target == agent.ErrMediaLimit
}

// RetryHint says whether a failed request may be retried and how long to wait.
func (e *Error) RetryHint() agent.RetryHint {
	switch e.Kind {
	case ErrStatus:
		if retryableStatus(e.StatusCode) {
			return agent.RetryHint{Retryable: true, Timeout: e.StatusCode == http.StatusRequestTimeout, After: e.RetryAfter}
		}
	case ErrIdle:
		return agent.RetryHint{Retryable: true, Timeout: true}
	case ErrRead:
		var network net.Error
		timeout := errors.As(e.Err, &network) && network.Timeout()
		retryable := !errors.Is(e.Err, context.Canceled) && !errors.Is(e.Err, context.DeadlineExceeded)
		return agent.RetryHint{Retryable: retryable, Timeout: timeout}
	}
	return agent.RetryHint{}
}

// retryableStatus reports whether an HTTP status is a transient failure worth retrying.
func retryableStatus(code int) bool {
	switch code {
	case http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable,
		http.StatusGatewayTimeout, 529:
		return true
	}
	return false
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
	c := &Client{
		BaseURL: cfg.BaseURL, ChatPath: cfg.ChatPath, Model: model, APIKey: key,
		ProviderID: cfg.ID, Preset: cfg.Preset,
	}
	c.loadCompat()
	return c
}

// loadCompat applies what earlier clients learned about this endpoint.
func (c *Client) loadCompat() {
	value, ok := endpointCompat.Load(c.compatKey())
	if !ok {
		return
	}
	state := value.(compatState)
	c.compatMu.Lock()
	c.noStreamOptions = state.noStreamOptions
	c.noReasoning = state.noReasoning
	c.maxOutputStyle = state.maxOutputStyle
	c.compatMu.Unlock()
}

// saveCompat remembers what this client learned about its endpoint.
func (c *Client) saveCompat() {
	c.compatMu.Lock()
	state := compatState{
		noStreamOptions: c.noStreamOptions,
		noReasoning:     c.noReasoning,
		maxOutputStyle:  c.maxOutputStyle,
	}
	c.compatMu.Unlock()
	endpointCompat.Store(c.compatKey(), state)
}

// compatKey names one endpoint and model for the fallback cache.
func (c *Client) compatKey() string {
	return c.ProviderID + "\x00" + c.endpoint() + "\x00" + c.Model
}

type chatRequest struct {
	Model               string             `json:"model"`
	Messages            []chatMessage      `json:"messages"`
	Stream              bool               `json:"stream"`
	StreamOptions       *chatStreamOptions `json:"stream_options,omitempty"`
	Tools               []chatTool         `json:"tools,omitempty"`
	ReasoningEffort     string             `json:"reasoning_effort,omitempty"`
	Thinking            *chatThinking      `json:"thinking,omitempty"`
	MaxTokens           int                `json:"max_tokens,omitempty"`
	MaxCompletionTokens int                `json:"max_completion_tokens,omitempty"`
}

type chatStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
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

// requestBody builds the request body before compatibility fallbacks are applied.
func (c *Client) requestBody(messages []agent.Message, tools []agent.ToolDef) (chatRequest, error) {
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
				return chatRequest{}, fmt.Errorf("tool %s schema: %w", tool.Name, err)
			}
		}
		body.Tools = append(body.Tools, item)
	}
	return body, nil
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

// streamResponse starts the goroutine that turns a response body into chunks.
func (c *Client) streamResponse(ctx context.Context, resp *http.Response) <-chan agent.Chunk {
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
		reader := bufio.NewReaderSize(body, 64*1024)
		if jsonResponse(resp, reader) {
			sendJSONResponse(ctx, ch, reader)
			return
		}
		sawDone, sawFinish := false, false
		for {
			raw, readErr := reader.ReadString('\n')
			if line := strings.TrimSpace(raw); line != "" && !strings.HasPrefix(line, ":") {
				if payload, ok := strings.CutPrefix(line, "data:"); ok {
					payload = strings.TrimSpace(payload)
					if payload == "[DONE]" {
						sawDone = true
						break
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
						text := event.Error.Message
						send(ctx, ch, agent.Chunk{Err: &Error{
							Kind:       ErrServer,
							Message:    text,
							Overflow:   contextOverflowText(text) || payloadTooLargeText(text),
							MediaLimit: mediaLimitText(text),
						}})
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
							sawFinish = true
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
			}
			if readErr != nil {
				if readErr == io.EOF {
					break
				}
				if ctx.Err() == nil {
					if body.Idle() {
						send(ctx, ch, agent.Chunk{Err: &Error{Kind: ErrIdle, Err: readErr}})
						return
					}
					send(ctx, ch, agent.Chunk{Err: &Error{Kind: ErrRead, Err: readErr}})
				}
				return
			}
		}
		if ctx.Err() == nil && !sawDone && !sawFinish {
			send(ctx, ch, agent.Chunk{Err: &Error{Kind: ErrRead, Err: io.ErrUnexpectedEOF}})
		}
	}()
	return ch
}

// jsonResponse reports whether a successful body is one non-streaming JSON response.
func jsonResponse(resp *http.Response, reader *bufio.Reader) bool {
	mediaType := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(mediaType, "application/json") && !strings.Contains(mediaType, "event-stream") {
		return true
	}
	head, err := reader.Peek(1)
	return err == nil && len(head) == 1 && (head[0] == '{' || head[0] == '[')
}

// sendJSONResponse turns one non-streaming completion into the chunks the loop reads.
func sendJSONResponse(ctx context.Context, ch chan<- agent.Chunk, reader *bufio.Reader) {
	raw, err := io.ReadAll(io.LimitReader(reader, 16<<20))
	if err != nil {
		if ctx.Err() == nil {
			send(ctx, ch, agent.Chunk{Err: &Error{Kind: ErrRead, Err: err}})
		}
		return
	}
	var event struct {
		ID      string          `json:"id"`
		Model   string          `json:"model"`
		Usage   *usagePayload   `json:"usage"`
		Error   json.RawMessage `json:"error"`
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content          json.RawMessage `json:"content"`
				ReasoningContent json.RawMessage `json:"reasoning_content"`
				Reasoning        json.RawMessage `json:"reasoning"`
				ReasoningText    json.RawMessage `json:"reasoning_text"`
				ReasoningDetails json.RawMessage `json:"reasoning_details"`
				ReasoningOpaque  string          `json:"reasoning_opaque"`
				ToolCalls        []jsonToolCall  `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &event); err != nil {
		if ctx.Err() == nil {
			send(ctx, ch, agent.Chunk{Err: &Error{Kind: ErrParse, Err: err}})
		}
		return
	}
	if len(event.Error) > 0 && string(event.Error) != "null" {
		send(ctx, ch, agent.Chunk{Err: &Error{Kind: ErrServer, Message: errorText(event.Error)}})
		return
	}
	response := &agent.ResponseMeta{ID: event.ID, Model: event.Model}
	if event.Usage != nil {
		response.Tokens = tokenUsage(event.Usage)
	}
	for _, choice := range event.Choices {
		if choice.FinishReason != "" {
			response.Finish = finishReason(choice.FinishReason)
			response.RawFinish = choice.FinishReason
		}
	}
	if response.ID != "" || response.Model != "" || response.Finish != "" || response.Tokens != nil {
		send(ctx, ch, agent.Chunk{Response: response})
	}
	var nativeField string
	var nativeDetails []json.RawMessage
	var nativeOpaque string
	for _, choice := range event.Choices {
		message := choice.Message
		reasoning, field := reasoningDelta(message.ReasoningContent, message.Reasoning, message.ReasoningText, message.ReasoningDetails)
		if field != "" && nativeField == "" {
			nativeField = field
		}
		if len(message.ReasoningDetails) > 0 {
			nativeDetails = mergeReasoningDetails(nativeDetails, message.ReasoningDetails)
		}
		if message.ReasoningOpaque != "" {
			nativeOpaque = message.ReasoningOpaque
		}
		if reasoning != "" {
			send(ctx, ch, agent.Chunk{Reasoning: reasoning})
		}
		if text := contentText(message.Content); text != "" {
			send(ctx, ch, agent.Chunk{Text: text})
		}
		for i, call := range message.ToolCalls {
			send(ctx, ch, agent.Chunk{ToolCall: &agent.ToolCallDelta{
				Index: i, ID: call.ID, Name: call.Function.Name, Arguments: call.Function.Arguments,
			}})
		}
	}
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
}

type jsonToolCall struct {
	ID       string `json:"id"`
	Function struct {
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"function"`
}

// contentText reads a non-streaming message's content as text parts.
func contentText(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var parts []chatContentPart
	if json.Unmarshal(raw, &parts) != nil {
		return ""
	}
	var b strings.Builder
	for _, part := range parts {
		if part.Type == "text" {
			b.WriteString(part.Text)
		}
	}
	return b.String()
}

// errorText reads an error event's message, as an object or a string.
func errorText(raw json.RawMessage) string {
	var object struct {
		Message string `json:"message"`
	}
	if json.Unmarshal(raw, &object) == nil && object.Message != "" {
		return object.Message
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	return strings.TrimSpace(string(raw))
}

// unsupportedField reports whether a failed status complains about one of the given request fields.
func unsupportedField(status int, body string, fields ...string) bool {
	if status != http.StatusBadRequest && status != http.StatusUnprocessableEntity {
		return false
	}
	lower := strings.ToLower(body)
	mentioned := false
	for _, field := range fields {
		if strings.Contains(lower, field) {
			mentioned = true
			break
		}
	}
	if !mentioned {
		return false
	}
	for _, hint := range []string{"unsupported", "not supported", "does not support", "unknown", "unrecognized", "not recognized", "extra", "not permitted", "not allowed", "invalid", "unexpected"} {
		if strings.Contains(lower, hint) {
			return true
		}
	}
	return false
}

// parseRetryAfter reads a Retry-After header in seconds or HTTP-date form.
func parseRetryAfter(value string) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds <= 0 {
			return 0
		}
		return time.Duration(seconds) * time.Second
	}
	if when, err := http.ParseTime(value); err == nil {
		if delay := time.Until(when); delay > 0 {
			return delay
		}
	}
	return 0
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

// contextOverflow reports a failed status that refused the request for exceeding the context window or payload size.
func contextOverflow(status int, body string) bool {
	if status != http.StatusBadRequest && status != http.StatusRequestEntityTooLarge && status != http.StatusUnprocessableEntity {
		return false
	}
	return status == http.StatusRequestEntityTooLarge || contextOverflowText(body) || payloadTooLargeText(body)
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

// mediaLimit reports a failed status caused by too many or too large inline pictures.
func mediaLimit(status int, body string) bool {
	if status != http.StatusBadRequest && status != http.StatusRequestEntityTooLarge && status != http.StatusUnprocessableEntity {
		return false
	}
	return status == http.StatusRequestEntityTooLarge || mediaLimitText(body)
}

// mediaLimitText recognizes provider refusals for too many or too large media attachments.
func mediaLimitText(text string) bool {
	return payloadTooLargeText(text) || mediaCountLimitText(text)
}

// payloadTooLargeText recognizes provider refusals for an oversized request payload.
func payloadTooLargeText(text string) bool {
	lower := strings.ToLower(text)
	for _, phrase := range []string{
		"payload too large",
		"request body is too large",
		"request body too large",
		"request too large",
		"request entity too large",
		"content too large",
		"body too large",
		"exceeds the maximum size",
	} {
		if strings.Contains(lower, phrase) {
			return true
		}
	}
	return false
}

// mediaCountLimitText recognizes provider refusals for too many or too large pictures.
func mediaCountLimitText(text string) bool {
	lower := strings.ToLower(text)
	for _, phrase := range []string{
		"too many images",
		"too many image",
		"too many attachments",
		"maximum number of images",
		"max images",
		"image limit",
		"media_limit",
		"media limit",
		"too many media",
		"number of images",
		"image is too large",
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
