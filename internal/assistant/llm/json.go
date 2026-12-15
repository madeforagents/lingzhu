package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"lingzhu/internal/assistant/agent"
)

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
