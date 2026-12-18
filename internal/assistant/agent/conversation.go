package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Conversation modes.
const (
	// ModeBuild offers every tool.
	ModeBuild = "build"
	// ModePlan offers only tools that read, so a reply can research and propose without changing files.
	ModePlan = "plan"
)

// Conversation is one chat: its title, its draft, its messages, the model that answers it, and when it last changed.
type Conversation struct {
	ID        uint64
	Title     string
	Draft     string
	Messages  []*Message
	UpdatedAt time.Time

	// Mode is ModeBuild (also empty, for conversations saved before modes) or ModePlan.
	Mode string
	// TitleCustom says the title came from the user or the model, so it is not derived from the first message again.
	TitleCustom bool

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
	// NativeWindow is a provider-made replacement window for the messages up to SummaryCutoff, stamped with the provider and model that made it; it replays only there.
	NativeWindow   []json.RawMessage
	NativeProvider string
	NativeModel    string
	// InstructionDigests is the digest of each instruction file the conversation last ran under, so a change can be named once.
	InstructionDigests map[string]string
	// InstructionsBase is the project instructions baked into the conversation's system prompt, and InstructionsText is the latest snapshot.
	InstructionsBase string
	InstructionsText string
	// SkillsBase is the skills list baked into the conversation's system prompt, and SkillsText is the latest list.
	SkillsBase string
	SkillsText string
	// ActiveTools lists the deferred MCP tools loaded by search inside execute, so later turns can call them in execute.
	ActiveTools []string
	// ToolDigests is the digest of each deferred tool the conversation last ran under, so a catalog change can be named once.
	ToolDigests map[string]string
	// Compacting reports that the old history is being summarized.
	Compacting bool
	// ContextTokens is the estimated size of the last request.
	ContextTokens int
	// mediaCapped and mediaImages/mediaBytes remember tightened picture limits learned from a provider refusal.
	mediaCapped bool
	mediaImages int
	mediaBytes  int
	// skillsSeeded marks that the conversation's baseline skills list has been chosen.
	skillsSeeded bool

	running  atomic.Bool
	stopping atomic.Bool
	cancel   context.CancelFunc
	// toolActive says a tool call is executing, so a steer waits for the safe step boundary instead of stopping it.
	toolActive atomic.Bool
	steerMu    sync.Mutex
	steers     []string
	// view is the latest immutable copy the interface reads while a reply streams; viewRev changes with it.
	view    atomic.Pointer[Conversation]
	viewRev uint64
	isView  bool
}

// PublishView copies the conversation for the interface. Only the goroutine that owns the live messages may call it.
func (conv *Conversation) PublishView() {
	snapshot := &Conversation{
		ID:                 conv.ID,
		Title:              conv.Title,
		Draft:              conv.Draft,
		UpdatedAt:          conv.UpdatedAt,
		Mode:               conv.Mode,
		TitleCustom:        conv.TitleCustom,
		ModelProvider:      conv.ModelProvider,
		ModelID:            conv.ModelID,
		ReasoningEffort:    conv.ReasoningEffort,
		SessionID:          conv.SessionID,
		Workspace:          conv.Workspace,
		Closed:             conv.Closed,
		Temporary:          conv.Temporary,
		Queued:             append([]string(nil), conv.Queued...),
		Summary:            conv.Summary,
		SummaryCutoff:      conv.SummaryCutoff,
		NativeWindow:       append([]json.RawMessage(nil), conv.NativeWindow...),
		NativeProvider:     conv.NativeProvider,
		NativeModel:        conv.NativeModel,
		InstructionDigests: cloneDigests(conv.InstructionDigests),
		InstructionsBase:   conv.InstructionsBase,
		InstructionsText:   conv.InstructionsText,
		SkillsBase:         conv.SkillsBase,
		SkillsText:         conv.SkillsText,
		ActiveTools:        append([]string(nil), conv.ActiveTools...),
		ToolDigests:        cloneDigests(conv.ToolDigests),
		Compacting:         conv.Compacting,
		ContextTokens:      conv.ContextTokens,
		isView:             true,
	}
	snapshot.running.Store(conv.running.Load())
	snapshot.stopping.Store(conv.stopping.Load())
	conv.viewRev++
	snapshot.viewRev = conv.viewRev
	snapshot.Messages = make([]*Message, len(conv.Messages))
	for i, m := range conv.Messages {
		if !m.Done || i == len(conv.Messages)-1 {
			snapshot.Messages[i] = m.Snapshot()
		} else {
			snapshot.Messages[i] = m
		}
	}
	conv.view.Store(snapshot)
}

// View returns the immutable view while a reply runs, and the live conversation once it is idle.
func (conv *Conversation) View() *Conversation {
	if !conv.running.Load() {
		return conv
	}
	if view := conv.view.Load(); view != nil {
		return view
	}
	return conv
}

// IsView reports whether this conversation is an immutable interface snapshot.
func (conv *Conversation) IsView() bool { return conv.isView }

// ViewRevision names the latest published view, or zero while the conversation is idle.
func (conv *Conversation) ViewRevision() uint64 {
	if conv.isView {
		return conv.viewRev
	}
	if !conv.running.Load() {
		return 0
	}
	if view := conv.view.Load(); view != nil {
		return view.viewRev
	}
	return 0
}

// NewConversation makes an empty conversation with id.
func NewConversation(id uint64) *Conversation {
	return &Conversation{ID: id, UpdatedAt: time.Now(), SessionID: NewSessionID()}
}

// ForkAt copies the conversation up to and including the message with id, under a new id and session, so the copy can diverge without touching the original. It returns nil when no such message exists.
func (conv *Conversation) ForkAt(id uint64, newID uint64) *Conversation {
	idx := -1
	for i, m := range conv.Messages {
		if m.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return nil
	}
	forked := &Conversation{
		ID:                 newID,
		Title:              conv.Title,
		TitleCustom:        conv.TitleCustom,
		Mode:               conv.Mode,
		UpdatedAt:          time.Now(),
		ModelProvider:      conv.ModelProvider,
		ModelID:            conv.ModelID,
		ReasoningEffort:    conv.ReasoningEffort,
		SessionID:          NewSessionID(),
		Workspace:          conv.Workspace,
		InstructionDigests: cloneDigests(conv.InstructionDigests),
		InstructionsBase:   conv.InstructionsBase,
		InstructionsText:   conv.InstructionsText,
		SkillsBase:         conv.SkillsBase,
		SkillsText:         conv.SkillsText,
		ActiveTools:        append([]string(nil), conv.ActiveTools...),
		ToolDigests:        cloneDigests(conv.ToolDigests),
		skillsSeeded:       true,
	}
	for _, m := range conv.Messages[:idx+1] {
		copied := m.Snapshot()
		copied.Done = true
		forked.Messages = append(forked.Messages, copied)
	}
	if conv.Summary != "" && conv.SummaryCutoff < conv.Messages[idx].ID {
		forked.Summary = conv.Summary
		forked.SummaryCutoff = conv.SummaryCutoff
	}
	if len(conv.NativeWindow) > 0 && conv.SummaryCutoff < conv.Messages[idx].ID {
		forked.NativeWindow = append([]json.RawMessage(nil), conv.NativeWindow...)
		forked.NativeProvider = conv.NativeProvider
		forked.NativeModel = conv.NativeModel
		forked.SummaryCutoff = conv.SummaryCutoff
	}
	return forked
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

// RunningTool reports whether a tool call is executing right now.
func (conv *Conversation) RunningTool() bool { return conv.toolActive.Load() }

// QueueSteer holds text for delivery at the next model step, so a running tool is not stopped.
func (conv *Conversation) QueueSteer(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" || !conv.running.Load() {
		return false
	}
	conv.steerMu.Lock()
	conv.steers = append(conv.steers, text)
	conv.steerMu.Unlock()
	return true
}

// takeSteers returns the steers queued since the last step.
func (conv *Conversation) takeSteers() []string {
	conv.steerMu.Lock()
	defer conv.steerMu.Unlock()
	out := conv.steers
	conv.steers = nil
	return out
}

// clearSteers drops steers that were never delivered, as a stopped turn does.
func (conv *Conversation) clearSteers() {
	conv.steerMu.Lock()
	conv.steers = nil
	conv.steerMu.Unlock()
}

// Busy reports whether the conversation is running a reply, streaming or compacting its history, so it takes no new prompt yet.
func (conv *Conversation) Busy() bool {
	return conv.running.Load() || conv.Streaming() || conv.Compacting
}

// Stopping reports whether the user stopped a running reply the loop has yet to finish.
func (conv *Conversation) Stopping() bool { return conv.stopping.Load() }

// Send appends text as the user's message and streams the reply from the model. It reports whether it sent anything; without a model it refuses.
func (conv *Conversation) Send(text string, opts SendOptions) bool {
	text = strings.TrimSpace(text)
	if text == "" || conv.Busy() || opts.Model == nil {
		return false
	}
	conv.Draft = ""
	conv.UpdatedAt = time.Now()
	sent := conv.add(RoleUser, text, true)
	if len(opts.Attachments) > 0 {
		sent.Parts = append(sent.Parts, Part{Type: PartText, Text: text, Status: PartDone})
	}
	for _, attachment := range opts.Attachments {
		sent.Parts = append(sent.Parts, Part{
			Type:  PartImage,
			Text:  attachment.Mime,
			Input: attachment.Name,
			Image: attachment.Data,
		})
	}
	if conv.Title == "" {
		conv.Title = titleFrom(text)
	}
	if opts.OnStart != nil {
		opts.OnStart()
	}
	ctx, cancel := context.WithCancel(context.Background())
	conv.cancel = cancel
	conv.running.Store(true)
	conv.PublishView()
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
	conv.running.Store(true)
	conv.PublishView()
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

// Stop ends the reply that is streaming; a running reply is left for its loop to finish, so only the loop writes it.
func (conv *Conversation) Stop() {
	if conv.running.Load() {
		conv.stopping.Store(true)
		if conv.cancel != nil {
			conv.cancel()
			conv.cancel = nil
		}
		return
	}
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
	conv.clearSteers()
}

// history copies the messages to send with the default media budget.
func (conv *Conversation) history(prompt string) []Message {
	return conv.historyFor(prompt, MediaBudget{})
}

// historyFor copies the messages to send under base, applying caps learned from refusals.
func (conv *Conversation) historyFor(prompt string, base MediaBudget) []Message {
	return conv.historyWithMedia(prompt, conv.effectiveMediaBudget(base))
}

// nativeUsable reports whether the native window was made by this conversation's current model.
func (conv *Conversation) nativeUsable() bool {
	return len(conv.NativeWindow) > 0 && conv.NativeProvider != "" &&
		conv.NativeProvider == conv.ModelProvider && conv.NativeModel == conv.ModelID
}

// historyWithMedia copies the messages to send: what a model reads, without what it is about to write. Tool results follow the assistant message that asked for them.
func (conv *Conversation) historyWithMedia(prompt string, budget MediaBudget) []Message {
	out := make([]Message, 0, len(conv.Messages)+4)
	native := conv.nativeUsable()
	compacted := native || conv.Summary != ""
	system := prompt
	if conv.Summary != "" && !native {
		system = strings.TrimSpace(system + "\n\n# Previous conversation summary\n" + conv.Summary)
	}
	if system != "" {
		out = append(out, Message{Role: RoleSystem, Text: system})
	}
	if conv.InstructionsText != conv.InstructionsBase {
		text := conv.InstructionsText
		if strings.TrimSpace(text) == "" {
			text = "(project instructions were removed)"
		}
		out = append(out, Message{Role: RoleSystem, Text: "# Project instructions update\n" + text})
	}
	if conv.SkillsText != conv.SkillsBase {
		text := conv.SkillsText
		if strings.TrimSpace(text) == "" {
			text = "(no skills are available)"
		}
		out = append(out, Message{Role: RoleSystem, Text: "# Skills update\nLoad a skill's full instructions with the skill tool when a task matches one:\n" + text})
	}
	if native {
		out = append(out, Message{Role: RoleSystem, NativeItems: append([]json.RawMessage(nil), conv.NativeWindow...)})
	}
	lastUser := -1
	for i, m := range slices.Backward(conv.Messages) {
		if m.Role == RoleUser {
			lastUser = i
			break
		}
	}
	for i, m := range conv.Messages {
		if compacted && m.ID <= conv.SummaryCutoff {
			if !native && i == lastUser {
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
			if images := copied.toolImages(call.ID); len(images) > 0 {
				out = append(out, Message{Role: RoleUser, Images: images})
			}
		}
	}
	return trimHistoryMedia(out, budget)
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
