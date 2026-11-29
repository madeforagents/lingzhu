// Package llm talks to OpenAI-compatible chat completion APIs, streaming
// replies as they come.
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
	"strings"

	"lingzhu/internal/agent"
)

// Client is an OpenAI-compatible chat completion endpoint.
type Client struct {
	BaseURL  string
	ChatPath string
	Model    string
	APIKey   string
	// Headers are sent with each request, such as a provider's session
	// routing header.
	Headers map[string]string
	// HTTP is the client requests go through; nil uses http.DefaultClient.
	HTTP *http.Client

	text ErrorText
}

// ErrorText says the errors Stream reports, in the app's language. A nil
// field says its error in English.
type ErrorText struct {
	// Status says a reply with an HTTP status other than 2xx.
	Status func(status, body string) string
	// Parse says a server event that is not JSON.
	Parse func(err error) string
	// Server says an error event from the service.
	Server func(message string) string
	// Read says a failure reading the stream.
	Read func(err error) string
}

func (t ErrorText) status(status, body string) string {
	if t.Status != nil {
		return t.Status(status, body)
	}
	return fmt.Sprintf("model service returned %s: %s", status, body)
}

func (t ErrorText) parse(err error) string {
	if t.Parse != nil {
		return t.Parse(err)
	}
	return fmt.Sprintf("could not parse the model reply: %v", err)
}

func (t ErrorText) server(message string) string {
	if t.Server != nil {
		return t.Server(message)
	}
	return fmt.Sprintf("model service error: %s", message)
}

func (t ErrorText) read(err error) string {
	if t.Read != nil {
		return t.Read(err)
	}
	return fmt.Sprintf("could not read the model reply: %v", err)
}

// New makes a client for the API at baseURL, such as
// "https://api.deepseek.com/v1", saying its errors through text, if given.
func New(baseURL, model, key string, text ...ErrorText) *Client {
	c := &Client{BaseURL: baseURL, Model: model, APIKey: key}
	if len(text) > 0 {
		c.text = text[0]
	}
	return c
}

type chatRequest struct {
	Model    string        `json:"model"`
	Messages []chatMessage `json:"messages"`
	Stream   bool          `json:"stream"`
	Tools    []chatTool    `json:"tools,omitempty"`
}

type chatMessage struct {
	Role       string         `json:"role"`
	Content    string         `json:"content"`
	ToolCalls  []chatToolCall `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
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

// Stream sends messages and the tools the model may call, then streams its
// reply and tool calls.
func (c *Client) Stream(ctx context.Context, messages []agent.Message, tools []agent.ToolDef) (<-chan agent.Chunk, error) {
	body := chatRequest{Model: c.Model, Stream: true}
	for _, m := range messages {
		role := "user"
		switch m.Role {
		case agent.RoleAssistant:
			role = "assistant"
		case agent.RoleSystem:
			role = "system"
		case agent.RoleTool:
			role = "tool"
		}
		message := chatMessage{Role: role, Content: m.Text, ToolCallID: m.ToolCallID}
		for _, call := range m.ToolCalls {
			message.ToolCalls = append(message.ToolCalls, chatToolCall{
				ID:       call.ID,
				Type:     "function",
				Function: chatCallFunction{Name: call.Name, Arguments: call.Arguments},
			})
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
		req.Header.Set("User-Agent", "Lingzhu/0.1.0")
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
		return nil, errors.New(c.text.status(resp.Status, strings.TrimSpace(string(msg))))
	}
	ch := make(chan agent.Chunk)
	go func() {
		defer resp.Body.Close()
		defer close(ch)
		scanner := bufio.NewScanner(resp.Body)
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
				Choices []struct {
					Delta struct {
						Content          string          `json:"content"`
						ReasoningContent json.RawMessage `json:"reasoning_content"`
						Reasoning        json.RawMessage `json:"reasoning"`
						ReasoningDetails json.RawMessage `json:"reasoning_details"`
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
				send(ctx, ch, agent.Chunk{Err: errors.New(c.text.parse(err))})
				return
			}
			if event.Error != nil {
				send(ctx, ch, agent.Chunk{Err: errors.New(c.text.server(event.Error.Message))})
				return
			}
			for _, choice := range event.Choices {
				reasoning := reasoningText(choice.Delta.ReasoningContent)
				if reasoning == "" {
					reasoning = reasoningText(choice.Delta.Reasoning)
				}
				if reasoning == "" {
					reasoning = reasoningText(choice.Delta.ReasoningDetails)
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
			send(ctx, ch, agent.Chunk{Err: errors.New(c.text.read(err))})
		}
	}()
	return ch, nil
}

// reasoningText reads the reasoning a provider streams, in the shapes
// providers use: a string, an object's text or content, or a list of those.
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
	}
	if json.Unmarshal(raw, &object) == nil {
		if object.Content != "" {
			return object.Content
		}
		return object.Text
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
	base := strings.TrimRight(c.BaseURL, "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	if c.ChatPath != "" {
		return base + slash(c.ChatPath)
	}
	return base + "/chat/completions"
}

// slash puts one leading slash on path.
func slash(path string) string {
	if strings.HasPrefix(path, "/") {
		return path
	}
	return "/" + path
}

// send sends chunk unless the request was canceled first.
func send(ctx context.Context, ch chan<- agent.Chunk, chunk agent.Chunk) {
	select {
	case ch <- chunk:
	case <-ctx.Done():
	}
}
