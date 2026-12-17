package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
)

// ResponsesClient is an OpenAI Responses API endpoint, used where a native compaction window must replay.
type ResponsesClient struct {
	BaseURL         string
	Model           string
	APIKey          string
	ProviderID      string
	Headers         map[string]string
	ReasoningEffort string
	MaxOutput       int
	HTTP            *http.Client
	IdleTimeout     time.Duration
}

// NewResponses makes a Responses client for the provider at cfg.
func NewResponses(cfg provider.Config, model, key string) *ResponsesClient {
	return &ResponsesClient{
		BaseURL: cfg.BaseURL, Model: model, APIKey: key, ProviderID: cfg.ID,
	}
}

type responsesRequest struct {
	Model           string              `json:"model"`
	Input           []json.RawMessage   `json:"input"`
	Tools           []responsesTool     `json:"tools,omitempty"`
	Stream          bool                `json:"stream"`
	Reasoning       *responsesReasoning `json:"reasoning,omitempty"`
	MaxOutputTokens int                 `json:"max_output_tokens,omitempty"`
}

type responsesReasoning struct {
	Effort string `json:"effort,omitempty"`
}

type responsesTool struct {
	Type        string `json:"type"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Parameters  any    `json:"parameters"`
}

type responsesTextPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type responsesImagePart struct {
	Type     string `json:"type"`
	ImageURL string `json:"image_url"`
}

type responsesMessageItem struct {
	Role    string `json:"role"`
	Content []any  `json:"content"`
}

type responsesCallItem struct {
	Type      string `json:"type"`
	CallID    string `json:"call_id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type responsesOutputItem struct {
	Type   string `json:"type"`
	CallID string `json:"call_id"`
	Output string `json:"output"`
}

// Stream sends messages and tools to the Responses API and streams the reply.
func (c *ResponsesClient) Stream(ctx context.Context, messages []agent.Message, tools []agent.ToolDef) (<-chan agent.Chunk, error) {
	data, err := c.marshalRequest(messages, tools, false)
	if err != nil {
		return nil, err
	}
	resp, err := c.post(ctx, data)
	if err != nil {
		return nil, err
	}
	return c.streamResponse(ctx, resp), nil
}

// CompactNative asks the provider to compact the window and returns the replacement to replay.
func (c *ResponsesClient) CompactNative(ctx context.Context, messages []agent.Message, tools []agent.ToolDef, keepTokens int) ([]json.RawMessage, *agent.TokenUsage, error) {
	data, err := c.marshalRequest(messages, tools, true)
	if err != nil {
		return nil, nil, err
	}
	resp, err := c.post(ctx, data)
	if err != nil {
		return nil, nil, err
	}
	defer resp.Body.Close()
	checkpoint, usage, err := c.readCompaction(ctx, resp)
	if err != nil {
		return nil, nil, err
	}
	window := retainedUserItems(messages, keepTokens)
	window = append(window, checkpoint)
	return window, usage, nil
}

// marshalRequest builds one Responses request body, with a compaction trigger item when asked.
func (c *ResponsesClient) marshalRequest(messages []agent.Message, tools []agent.ToolDef, trigger bool) ([]byte, error) {
	input, err := responsesInput(messages)
	if err != nil {
		return nil, err
	}
	if trigger {
		input = append(input, json.RawMessage(`{"type":"compaction_trigger"}`))
	}
	body := responsesRequest{Model: c.Model, Input: input, Stream: true, MaxOutputTokens: c.MaxOutput}
	if c.ReasoningEffort != "" {
		body.Reasoning = &responsesReasoning{Effort: c.ReasoningEffort}
	}
	for _, tool := range tools {
		item := responsesTool{Type: "function", Name: tool.Name, Description: tool.Description}
		if len(tool.Parameters) > 0 {
			if err := json.Unmarshal(tool.Parameters, &item.Parameters); err != nil {
				return nil, fmt.Errorf("tool %s schema: %w", tool.Name, err)
			}
		}
		body.Tools = append(body.Tools, item)
	}
	return json.Marshal(body)
}

// post sends one Responses request and reports a non-2xx reply as an error.
func (c *ResponsesClient) post(ctx context.Context, data []byte) (*http.Response, error) {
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
	return resp, nil
}

// endpoint is the Responses API URL for this client.
func (c *ResponsesClient) endpoint() string {
	return provider.Config{BaseURL: c.BaseURL}.ResponsesURL()
}

// idleTimeout is how long this client lets a stream stay silent.
func (c *ResponsesClient) idleTimeout() time.Duration {
	if c.IdleTimeout > 0 {
		return c.IdleTimeout
	}
	return defaultIdleTimeout
}

// retainedUserItems are the newest user messages within keepTokens, as input items.
func retainedUserItems(messages []agent.Message, keepTokens int) []json.RawMessage {
	var picked []agent.Message
	total := 0
	for _, message := range slices.Backward(messages) {
		if message.Role != agent.RoleUser || len(message.NativeItems) > 0 || strings.TrimSpace(message.Text) == "" {
			continue
		}
		cost := (len([]rune(message.Text)) + 3) / 4
		if len(picked) > 0 && total+cost > keepTokens {
			break
		}
		total += cost
		picked = append(picked, message)
	}
	items := make([]json.RawMessage, 0, len(picked))
	for _, message := range slices.Backward(picked) {
		if item, ok := responsesUserItem(message); ok {
			items = append(items, item)
		}
	}
	return items
}

// responsesInput converts history messages to Responses items, expanding native windows verbatim.
func responsesInput(messages []agent.Message) ([]json.RawMessage, error) {
	items := make([]json.RawMessage, 0, len(messages))
	appendItem := func(value any) error {
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		items = append(items, data)
		return nil
	}
	for _, message := range messages {
		if len(message.NativeItems) > 0 {
			items = append(items, message.NativeItems...)
			continue
		}
		switch message.Role {
		case agent.RoleTool:
			if err := appendItem(responsesOutputItem{Type: "function_call_output", CallID: message.ToolCallID, Output: message.Text}); err != nil {
				return nil, err
			}
		case agent.RoleAssistant:
			if message.Text != "" {
				if err := appendItem(responsesMessageItem{Role: "assistant", Content: []any{responsesTextPart{Type: "output_text", Text: message.Text}}}); err != nil {
					return nil, err
				}
			}
			for _, call := range message.ToolCalls {
				if err := appendItem(responsesCallItem{Type: "function_call", CallID: call.ID, Name: call.Name, Arguments: call.Arguments}); err != nil {
					return nil, err
				}
			}
		default:
			if item, ok := responsesUserItem(message); ok {
				items = append(items, item)
			}
		}
	}
	return items, nil
}

// responsesUserItem converts one user or system message to an input item.
func responsesUserItem(message agent.Message) (json.RawMessage, bool) {
	role := "user"
	if message.Role == agent.RoleSystem || message.Role == agent.RoleNotice {
		role = "system"
	}
	var content []any
	if message.Text != "" {
		content = append(content, responsesTextPart{Type: "input_text", Text: message.Text})
	}
	images := append([]string(nil), message.Images...)
	if message.Role == agent.RoleUser {
		for _, part := range message.Parts {
			if part.Type == agent.PartImage && part.Image != "" {
				images = append(images, part.Image)
			}
		}
	}
	for _, image := range images {
		content = append(content, responsesImagePart{Type: "input_image", ImageURL: image})
	}
	if len(content) == 0 {
		return nil, false
	}
	data, err := json.Marshal(responsesMessageItem{Role: role, Content: content})
	if err != nil {
		return nil, false
	}
	return data, true
}

type responsesEvent struct {
	Type        string `json:"type"`
	Delta       string `json:"delta"`
	OutputIndex int    `json:"output_index"`
	Item        *struct {
		Type      string `json:"type"`
		ID        string `json:"id"`
		CallID    string `json:"call_id"`
		Name      string `json:"name"`
		Arguments string `json:"arguments"`
	} `json:"item"`
	Response *struct {
		ID     string            `json:"id"`
		Model  string            `json:"model"`
		Status string            `json:"status"`
		Usage  *usagePayload     `json:"usage"`
		Output []json.RawMessage `json:"output"`
		Error  *struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	} `json:"response"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
	Message string `json:"message"`
}

// responsesCallState tracks one function call being streamed.
type responsesCallState struct {
	ordinal   int
	id        string
	name      string
	arguments strings.Builder
}

// streamResponse turns a Responses SSE body into chunks.
func (c *ResponsesClient) streamResponse(ctx context.Context, resp *http.Response) <-chan agent.Chunk {
	ch := make(chan agent.Chunk)
	go func() {
		body := newIdleBody(resp.Body, c.idleTimeout())
		defer body.Close()
		defer close(ch)
		calls := map[int]*responsesCallState{}
		nextOrdinal := 0
		sawCompleted := false
		reader := bufio.NewReaderSize(body, 64*1024)
		for {
			raw, readErr := reader.ReadString('\n')
			if line := strings.TrimSpace(raw); strings.HasPrefix(line, "data:") {
				payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
				if payload == "[DONE]" {
					break
				}
				var event responsesEvent
				if err := json.Unmarshal([]byte(payload), &event); err != nil {
					send(ctx, ch, agent.Chunk{Err: &Error{Kind: ErrParse, Err: err}})
					return
				}
				done, failed := c.handleEvent(ctx, ch, event, calls, &nextOrdinal)
				if failed {
					return
				}
				if done {
					sawCompleted = true
					break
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
		if ctx.Err() == nil && !sawCompleted {
			send(ctx, ch, agent.Chunk{Err: &Error{Kind: ErrRead, Err: io.ErrUnexpectedEOF}})
		}
	}()
	return ch
}

// handleEvent routes one Responses event to chunks, reporting completion and failure.
func (c *ResponsesClient) handleEvent(ctx context.Context, ch chan<- agent.Chunk, event responsesEvent, calls map[int]*responsesCallState, nextOrdinal *int) (done, failed bool) {
	switch event.Type {
	case "response.output_text.delta":
		send(ctx, ch, agent.Chunk{Text: event.Delta})
	case "response.reasoning_summary_text.delta", "response.reasoning_text.delta":
		send(ctx, ch, agent.Chunk{Reasoning: event.Delta})
	case "response.output_item.added":
		if event.Item != nil && event.Item.Type == "function_call" {
			state := &responsesCallState{ordinal: *nextOrdinal, id: event.Item.CallID, name: event.Item.Name}
			*nextOrdinal++
			calls[event.OutputIndex] = state
			send(ctx, ch, agent.Chunk{ToolCall: &agent.ToolCallDelta{Index: state.ordinal, ID: state.id, Name: state.name}})
		}
	case "response.function_call_arguments.delta":
		state := responsesCallFor(calls, event.OutputIndex, nextOrdinal)
		state.arguments.WriteString(event.Delta)
		send(ctx, ch, agent.Chunk{ToolCall: &agent.ToolCallDelta{Index: state.ordinal, ID: state.id, Name: state.name, Arguments: event.Delta}})
	case "response.output_item.done":
		if event.Item != nil && event.Item.Type == "function_call" {
			state := responsesCallFor(calls, event.OutputIndex, nextOrdinal)
			if state.arguments.Len() == 0 && event.Item.Arguments != "" {
				send(ctx, ch, agent.Chunk{ToolCall: &agent.ToolCallDelta{Index: state.ordinal, ID: state.id, Name: state.name, Arguments: event.Item.Arguments}})
			}
		}
	case "response.failed":
		message := "response failed"
		if event.Response != nil && event.Response.Error != nil && event.Response.Error.Message != "" {
			message = event.Response.Error.Message
		}
		send(ctx, ch, agent.Chunk{Err: serverError(message)})
		return false, true
	case "error":
		message := event.Message
		if event.Error != nil && event.Error.Message != "" {
			message = event.Error.Message
		}
		send(ctx, ch, agent.Chunk{Err: serverError(message)})
		return false, true
	case "response.completed":
		finish := "stop"
		if len(calls) > 0 {
			finish = "tool-calls"
		}
		meta := &agent.ResponseMeta{Finish: finish}
		if event.Response != nil {
			meta.ID = event.Response.ID
			meta.Model = event.Response.Model
			meta.RawFinish = event.Response.Status
			if event.Response.Usage != nil {
				meta.Tokens = tokenUsage(event.Response.Usage)
			}
		}
		send(ctx, ch, agent.Chunk{Response: meta})
		return true, false
	}
	return false, false
}

// responsesCallFor returns the streamed call at an output index, making one when its start was missed.
func responsesCallFor(calls map[int]*responsesCallState, outputIndex int, nextOrdinal *int) *responsesCallState {
	if state, ok := calls[outputIndex]; ok {
		return state
	}
	state := &responsesCallState{ordinal: *nextOrdinal}
	*nextOrdinal++
	calls[outputIndex] = state
	return state
}

// serverError makes a service error event from its message.
func serverError(message string) error {
	return &Error{
		Kind:       ErrServer,
		Message:    message,
		Overflow:   contextOverflowText(message) || payloadTooLargeText(message),
		MediaLimit: mediaLimitText(message),
	}
}

// readCompaction reads a compaction reply until the checkpoint item arrives.
func (c *ResponsesClient) readCompaction(ctx context.Context, resp *http.Response) (json.RawMessage, *agent.TokenUsage, error) {
	body := newIdleBody(resp.Body, c.idleTimeout())
	defer body.Close()
	reader := bufio.NewReaderSize(body, 64*1024)
	for {
		raw, readErr := reader.ReadString('\n')
		if line := strings.TrimSpace(raw); strings.HasPrefix(line, "data:") {
			payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			if payload == "[DONE]" {
				break
			}
			var event responsesEvent
			if err := json.Unmarshal([]byte(payload), &event); err != nil {
				return nil, nil, &Error{Kind: ErrParse, Err: err}
			}
			switch event.Type {
			case "response.failed", "error":
				message := event.Message
				if event.Response != nil && event.Response.Error != nil {
					message = event.Response.Error.Message
				}
				if event.Error != nil && event.Error.Message != "" {
					message = event.Error.Message
				}
				return nil, nil, serverError(message)
			case "response.completed":
				if event.Response == nil {
					return nil, nil, errors.New("compaction reply carried no response")
				}
				for _, item := range event.Response.Output {
					var head struct {
						Type string `json:"type"`
					}
					if json.Unmarshal(item, &head) == nil && head.Type == "compaction" {
						return item, tokenUsage(event.Response.Usage), nil
					}
				}
				return nil, nil, errors.New("provider returned no compaction window")
			}
		}
		if readErr != nil {
			if readErr == io.EOF {
				break
			}
			if ctx.Err() != nil {
				return nil, nil, ctx.Err()
			}
			if body.Idle() {
				return nil, nil, &Error{Kind: ErrIdle, Err: readErr}
			}
			return nil, nil, &Error{Kind: ErrRead, Err: readErr}
		}
	}
	if ctx.Err() != nil {
		return nil, nil, ctx.Err()
	}
	return nil, nil, &Error{Kind: ErrRead, Err: io.ErrUnexpectedEOF}
}
