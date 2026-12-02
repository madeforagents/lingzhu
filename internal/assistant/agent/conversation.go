package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"
)

// Conversation is one chat: its title, its draft, its messages, the model that answers it, and when it last changed.
type Conversation struct {
	ID        uint64
	Title     string
	Draft     string
	Messages  []*Message
	UpdatedAt time.Time

	// ModelProvider and ModelID choose this conversation's model. Empty means it uses the first configured model.
	ModelProvider string
	ModelID       string
	// ReasoningEffort is the level the conversation's model accepts, as the model names it. Empty keeps the model's default.
	ReasoningEffort string

	// SessionID identifies the conversation to providers that route or cache by session, such as OpenCode Go.
	SessionID string

	// Workspace is the folder the agent works in. Empty means no tools.
	Workspace string

	// Closed hides a saved conversation from the sidebar while keeping its history in the database.
	Closed bool

	// Temporary is a draft conversation: its text and settings are kept between launches, but it becomes a saved session with its first message.
	Temporary bool

	// Queued holds prompts typed while a reply streamed, sent in order once it ends.
	Queued []string

	// Summary compacts the messages up to SummaryCutoff, which stays in the history so long conversations do not exceed the model's window.
	Summary       string
	SummaryCutoff uint64
	// InstructionDigests is the digest of each instruction file the conversation last ran under, so a change can be named once.
	InstructionDigests map[string]string
	// Compacting reports that the old history is being summarized.
	Compacting bool
	// ContextTokens is the estimated size of the last request.
	ContextTokens int

	running bool
	cancel  context.CancelFunc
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

// Busy reports whether the conversation is running a reply, streaming or compacting its history, so it takes no new prompt yet.
func (conv *Conversation) Busy() bool {
	return conv.running || conv.Streaming() || conv.Compacting
}

// Send appends text as the user's message and streams the reply from the model. It reports whether it sent anything; without a model it refuses.
func (conv *Conversation) Send(text string, opts SendOptions) bool {
	text = strings.TrimSpace(text)
	if text == "" || conv.Busy() || opts.Model == nil {
		return false
	}
	conv.Draft = ""
	conv.UpdatedAt = time.Now()
	conv.add(RoleUser, text, true)
	if conv.Title == "" {
		conv.Title = titleFrom(text)
	}
	if opts.OnStart != nil {
		opts.OnStart()
	}
	ctx, cancel := context.WithCancel(context.Background())
	conv.cancel = cancel
	conv.running = true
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

// Notice adds a quiet event to the timeline without asking the model to reply.
func (conv *Conversation) Notice(text string) bool {
	return conv.notice(text, nil)
}

// NoticeCard adds a quiet event whose row draws card instead of a plain line.
func (conv *Conversation) NoticeCard(text string, card *NoticeCard) bool {
	return conv.notice(text, card)
}

// notice adds a quiet event, drawing card when one is given.
func (conv *Conversation) notice(text string, card *NoticeCard) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	conv.UpdatedAt = time.Now()
	m := conv.add(RoleNotice, text, true)
	if card != nil {
		status := PartDone
		if card.Outcome == NoticeFailed {
			status = PartError
		}
		m.Parts = []Part{
			{Type: PartText, Text: text, Status: PartDone},
			{
				Type:       PartNotice,
				Status:     status,
				Tool:       card.Kind,
				Text:       card.Title,
				Input:      card.Command,
				Output:     card.Output,
				OutputID:   card.ID,
				ToolCallID: card.CallID,
				Outcome:    card.Outcome,
			},
		}
	}
	return true
}

// Wake adds a notice and streams the model's reply to it, without a user message.
func (conv *Conversation) Wake(text string, opts SendOptions) bool {
	text = strings.TrimSpace(text)
	if text == "" || conv.Busy() {
		return false
	}
	if !conv.notice(text, opts.Notice) {
		return false
	}
	if opts.OnStart != nil {
		opts.OnStart()
	}
	if opts.Model == nil {
		return true
	}
	ctx, cancel := context.WithCancel(context.Background())
	conv.cancel = cancel
	conv.running = true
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
	active := conv.Streaming()
	n := len(conv.Messages)
	if n > 0 && conv.Messages[n-1].Role == RoleAssistant {
		reply := conv.Messages[n-1]
		reply.Finish()
		reply.StopTools()
		reply.PartsDone()
		if active {
			if reply.Meta == nil {
				reply.Meta = &MessageMeta{}
			}
			reply.Meta.Retry = nil
			if reply.Meta.Error == nil {
				reply.Meta.Error = &MessageError{Kind: ErrorCanceled, Message: context.Canceled.Error()}
			}
		}
	}
	if conv.cancel != nil {
		conv.cancel()
		conv.cancel = nil
	}
	conv.Compacting = false
}

// history copies the messages to send: what a model reads, without what it is about to write. Tool results follow the assistant message that asked for them.
func (conv *Conversation) history(prompt string) []Message {
	out := make([]Message, 0, len(conv.Messages)+4)
	system := prompt
	if conv.Summary != "" {
		system = strings.TrimSpace(system + "\n\n# Previous conversation summary\n" + conv.Summary)
	}
	if system != "" {
		out = append(out, Message{Role: RoleSystem, Text: system})
	}
	lastUser := -1
	for i := len(conv.Messages) - 1; i >= 0; i-- {
		if conv.Messages[i].Role == RoleUser {
			lastUser = i
			break
		}
	}
	for i, m := range conv.Messages {
		if conv.Summary != "" && m.ID <= conv.SummaryCutoff {
			if i == lastUser {
				out = append(out, Message{Role: RoleUser, Text: summaryContinuation})
			}
			continue
		}
		if m.Role == RoleAssistant && !m.Done {
			continue
		}
		copied := *m
		copied.SyncParts()
		if copied.Role == RoleNotice {
			copied.Role = RoleSystem
			copied.Parts = nil
			copied.ToolCalls = nil
		}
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
