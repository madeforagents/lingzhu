package llm

import (
	"encoding/json"
	"fmt"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/provider"
)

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
		if len(m.NativeItems) > 0 {
			continue
		}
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
