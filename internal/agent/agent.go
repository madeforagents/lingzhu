// Package agent holds the conversation model of Lingzhu and the replies it
// streams from a model.
package agent

import (
	"context"
	"strings"
	"time"
)

// Role is who wrote a message.
type Role uint8

const (
	RoleUser Role = iota
	RoleAssistant
)

// Message is one turn of a conversation. Text grows while an assistant
// reply streams in; Done is true once it is whole, and Err says why a
// request failed.
type Message struct {
	ID   uint64 `json:"id"`
	Role Role   `json:"role"`
	Text string `json:"text"`
	Done bool   `json:"done"`
	Err  string `json:"err,omitempty"`
}

// Chunk is a piece of a streaming reply, or the error that ended it.
type Chunk struct {
	Text string
	Err  error
}

// Model answers a conversation's messages, streaming its reply.
type Model interface {
	Stream(ctx context.Context, messages []Message) (<-chan Chunk, error)
}

// Conversation is one chat: its title, its draft, its messages, and when it
// last changed.
type Conversation struct {
	ID        uint64     `json:"id"`
	Title     string     `json:"title"`
	Draft     string     `json:"draft,omitempty"`
	Messages  []*Message `json:"messages"`
	UpdatedAt time.Time  `json:"updatedAt,omitzero"`

	cancel context.CancelFunc
}

// NewConversation makes an empty conversation with id.
func NewConversation(id uint64) *Conversation {
	return &Conversation{ID: id, UpdatedAt: time.Now()}
}

// Streaming reports whether the last reply is still coming.
func (conv *Conversation) Streaming() bool {
	n := len(conv.Messages)
	return n > 0 && conv.Messages[n-1].Role == RoleAssistant && !conv.Messages[n-1].Done
}

// Send appends text as the user's message and streams the reply from
// model, or the demo when model is nil. post runs a function on the UI
// thread and draws a frame after it; nil, as in tests, completes the reply
// at once. It reports whether it sent anything.
func (conv *Conversation) Send(text string, post func(func()), model Model) bool {
	text = strings.TrimSpace(text)
	if text == "" || conv.Streaming() {
		return false
	}
	conv.Draft = ""
	conv.UpdatedAt = time.Now()
	conv.add(RoleUser, text, true)
	if conv.Title == "" {
		conv.Title = titleFrom(text)
	}
	history := conv.history()
	reply := conv.add(RoleAssistant, "", false)
	if post == nil {
		reply.Text, reply.Done = demoReply, true
		if d, ok := model.(Demo); ok && d.Reply != "" {
			reply.Text = d.Reply
		}
		return true
	}
	if model == nil {
		model = Demo{}
	}
	ctx, cancel := context.WithCancel(context.Background())
	conv.cancel = cancel
	go func() {
		defer cancel()
		ch, err := model.Stream(ctx, history)
		if err != nil {
			if ctx.Err() == nil {
				post(func() {
					reply.Err, reply.Done = err.Error(), true
				})
			}
			return
		}
		var text strings.Builder
		for chunk := range ch {
			if chunk.Err != nil {
				if ctx.Err() == nil {
					post(func() {
						reply.Err, reply.Done = chunk.Err.Error(), true
					})
				}
				return
			}
			if chunk.Text == "" {
				continue
			}
			text.WriteString(chunk.Text)
			content := text.String()
			post(func() {
				if reply.Done {
					return
				}
				reply.Text = content
			})
		}
		post(func() { reply.Done = true })
	}()
	return true
}

// Stop ends the reply that is streaming.
func (conv *Conversation) Stop() {
	n := len(conv.Messages)
	if n > 0 && conv.Messages[n-1].Role == RoleAssistant {
		conv.Messages[n-1].Done = true
	}
	if conv.cancel != nil {
		conv.cancel()
		conv.cancel = nil
	}
}

// history copies the messages to send: what a model reads, without what it
// is about to write.
func (conv *Conversation) history() []Message {
	out := make([]Message, len(conv.Messages))
	for i, m := range conv.Messages {
		out[i] = *m
	}
	return out
}

// add appends a message and returns it.
func (conv *Conversation) add(r Role, text string, done bool) *Message {
	m := &Message{ID: uint64(len(conv.Messages) + 1), Role: r, Text: text, Done: done}
	conv.Messages = append(conv.Messages, m)
	return m
}

// titleFrom makes a conversation title out of its first message.
func titleFrom(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	runes := []rune(text)
	if len(runes) > 24 {
		runes = append(runes[:24], '…')
	}
	return string(runes)
}
