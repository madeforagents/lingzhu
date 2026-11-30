package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

// Conversation is one chat: its title, its draft, its messages, the model
// that answers it, and when it last changed.
type Conversation struct {
	ID        uint64
	Title     string
	Draft     string
	Messages  []*Message
	UpdatedAt time.Time

	// ModelProvider and ModelID choose this conversation's model. Empty
	// means it uses the first configured model.
	ModelProvider string
	ModelID       string

	// SessionID identifies the conversation to providers that route or
	// cache by session, such as OpenCode Go.
	SessionID string

	// Workspace is the folder the agent works in. Empty means no tools.
	Workspace string

	// Closed hides a saved conversation from the sidebar while keeping its
	// history in the database.
	Closed bool

	// Temporary is a draft conversation: its text and settings are kept
	// between launches, but it becomes a saved session with its first
	// message.
	Temporary bool

	cancel context.CancelFunc
}

// NewConversation makes an empty conversation with id.
func NewConversation(id uint64) *Conversation {
	return &Conversation{ID: id, UpdatedAt: time.Now(), SessionID: NewSessionID()}
}

// NewSessionID makes an opaque id that is stable for the conversation.
func NewSessionID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return ""
	}
	return "ses_" + hex.EncodeToString(b[:])
}

// Streaming reports whether the last reply is still coming.
func (conv *Conversation) Streaming() bool {
	n := len(conv.Messages)
	return n > 0 && conv.Messages[n-1].Role == RoleAssistant && !conv.Messages[n-1].Done
}

// Send appends text as the user's message and streams the reply from the
// model, or the demo when it is nil. It reports whether it sent anything.
func (conv *Conversation) Send(text string, opts SendOptions) bool {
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
	if opts.Post == nil {
		if demo, ok := opts.Model.(Demo); opts.Model == nil || ok {
			reply := conv.add(RoleAssistant, "", false)
			if ok {
				reply.Text = demo.text()
			} else {
				reply.Text = demoReply
			}
			reply.Done = true
			reply.Parts = []Part{{Type: PartText, Text: reply.Text, Status: PartDone}}
			return true
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	conv.cancel = cancel
	if opts.Post == nil {
		defer cancel()
		conv.run(ctx, opts)
		return true
	}
	go func() {
		defer cancel()
		conv.run(ctx, opts)
	}()
	return true
}

// Stop ends the reply that is streaming.
func (conv *Conversation) Stop() {
	n := len(conv.Messages)
	if n > 0 && conv.Messages[n-1].Role == RoleAssistant {
		conv.Messages[n-1].Done = true
		conv.Messages[n-1].StopTools()
		conv.Messages[n-1].PartsDone()
	}
	if conv.cancel != nil {
		conv.cancel()
		conv.cancel = nil
	}
}

// history copies the messages to send: what a model reads, without what it
// is about to write. Tool results follow the assistant message that asked
// for them.
func (conv *Conversation) history(prompt string) []Message {
	out := make([]Message, 0, len(conv.Messages)+4)
	if prompt != "" {
		out = append(out, Message{Role: RoleSystem, Text: prompt})
	}
	for _, m := range conv.Messages {
		if m.Role == RoleAssistant && !m.Done {
			continue
		}
		// Parts are the record of a message; Text and ToolCalls follow them.
		copied := *m
		copied.SyncParts()
		out = append(out, copied)
		if copied.Role != RoleAssistant || len(copied.ToolCalls) == 0 {
			continue
		}
		for _, call := range copied.ToolCalls {
			out = append(out, Message{
				Role:       RoleTool,
				ToolCallID: call.ID,
				Text:       copied.toolOutput(call.ID),
			})
		}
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
