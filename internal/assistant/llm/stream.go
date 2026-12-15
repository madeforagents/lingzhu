package llm

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"lingzhu/internal/assistant/agent"
)

// defaultIdleTimeout is how long a stream may stay silent before it is treated as stalled.
const defaultIdleTimeout = 3 * time.Minute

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

// send sends chunk unless the request was canceled first.
func send(ctx context.Context, ch chan<- agent.Chunk, chunk agent.Chunk) {
	select {
	case ch <- chunk:
	case <-ctx.Done():
	}
}
