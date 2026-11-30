package agent

import (
	"context"
	"errors"
	"strings"
	"time"

	"lingzhu/internal/permission"
)

// maxToolSteps bounds a reply that keeps calling tools.
const maxToolSteps = 24

// run streams one reply, running its tool calls and asking the model again
// until it answers without one.
func (conv *Conversation) run(ctx context.Context, opts SendOptions) {
	if opts.OnFinish != nil {
		defer opts.OnFinish()
	}
	// Clear running before OnFinish, so a continuation sees an idle
	// conversation.
	defer func() { conv.running = false }()
	post := opts.Post
	if post == nil {
		post = func(func()) {}
	}
	model := opts.Model
	var defs []ToolDef
	if opts.Tools != nil {
		defs = opts.Tools.Tools()
	}
	addNotice := func(change InstructionChange) {
		if opts.InstructionsNotice == nil {
			return
		}
		if text := opts.InstructionsNotice(change); text != "" {
			conv.add(RoleNotice, text, true)
			post(func() {})
		}
	}
	var instructions InstructionSnapshot
	if opts.Instructions != nil {
		instructions = opts.Instructions()
	}
	if change, changed := conv.observeInstructions(instructions); changed {
		addNotice(change)
	}
	prompt := systemPrompt(conv.Workspace, defs, instructions.Text)
	for step := 0; step < maxToolSteps; step++ {
		if ctx.Err() != nil {
			return
		}
		// Check the cached instructions before every step, so a file saved
		// while a tool runs reaches the model at the next step.
		if step > 0 && opts.Instructions != nil {
			next := opts.Instructions()
			if change, changed := conv.observeInstructions(next); changed {
				addNotice(change)
				prompt = systemPrompt(conv.Workspace, defs, next.Text)
			}
		}
		messages := conv.history(prompt)
		conv.ContextTokens = estimateMessagesTokens(messages, defs)
		post(func() {})
		if conv.compactIfNeeded(ctx, opts, prompt, defs, post) {
			messages = conv.history(prompt)
			conv.ContextTokens = estimateMessagesTokens(messages, defs)
			post(func() {})
		}
		messages = fitMessages(messages, defs, conv.contextBudget(opts))
		conv.ContextTokens = estimateMessagesTokens(messages, defs)
		post(func() {})
		reply := conv.add(RoleAssistant, "", false)
		ch, err := model.Stream(ctx, messages, defs)
		if err != nil {
			if ctx.Err() == nil {
				reply.Err, reply.Done = sayError(opts, err), true
				reply.PartsDone()
				post(func() {})
			}
			return
		}
		textPart := -1
		reasoningPart := -1
		pending := map[int]*pendingCall{}
		for chunk := range ch {
			if chunk.Err != nil {
				if ctx.Err() == nil {
					reply.Err, reply.Done = sayError(opts, chunk.Err), true
					reply.PartsDone()
					post(func() {})
				}
				return
			}
			if chunk.Reasoning != "" {
				if reasoningPart < 0 {
					reply.Parts = append(reply.Parts, Part{Type: PartReasoning, Status: PartStreaming})
					reasoningPart = len(reply.Parts) - 1
				}
				reply.Parts[reasoningPart].Text += chunk.Reasoning
				post(func() {})
			}
			if chunk.Text != "" {
				if textPart < 0 {
					reply.Parts = append(reply.Parts, Part{Type: PartText, Status: PartStreaming})
					textPart = len(reply.Parts) - 1
				}
				reply.Text += chunk.Text
				reply.Parts[textPart].Text += chunk.Text
				post(func() {})
			}
			if chunk.ToolCall != nil {
				call := pending[chunk.ToolCall.Index]
				if call == nil {
					call = &pendingCall{}
					pending[chunk.ToolCall.Index] = call
				}
				call.add(chunk.ToolCall)
			}
		}
		if ctx.Err() != nil {
			reply.Done = true
			reply.PartsDone()
			return
		}
		if reasoningPart >= 0 {
			reply.Parts[reasoningPart].Status = PartDone
		}
		if textPart >= 0 {
			reply.Parts[textPart].Status = PartDone
		}
		calls := orderedCalls(pending)
		if len(calls) == 0 {
			reply.Done = true
			post(func() {})
			return
		}
		first := len(reply.Parts)
		for _, call := range calls {
			reply.Parts = append(reply.Parts, Part{
				Type:       PartTool,
				Status:     PartRunning,
				ToolCallID: call.ID,
				Tool:       call.Name,
				Input:      call.Arguments,
			})
		}
		post(func() {})
		for i, call := range calls {
			part := &reply.Parts[first+i]
			if opts.Tools == nil {
				part.Status = PartError
				part.Error = "no tools are available"
				part.ErrorKind = ErrorNoTools
				post(func() {})
				continue
			}
			result, err := opts.Tools.Execute(ctx, call)
			if ctx.Err() != nil {
				part.Status = PartError
				part.Error = ctx.Err().Error()
				part.ErrorKind = ErrorCanceled
				post(func() {})
				reply.Done = true
				return
			}
			if err != nil {
				part.Status = PartError
				part.Error = err.Error()
				part.ErrorKind = errorKind(err)
			} else {
				part.Status = PartDone
				part.Output = result.Output
				part.Diff = result.Diff
				part.OutputPath = result.OutputPath
				part.Truncated = result.Truncated
			}
			post(func() {})
		}
		reply.SyncParts()
		reply.Done = true
		post(func() {})
		if step == maxToolSteps-1 {
			last := conv.add(RoleAssistant, "", true)
			last.Err = ErrToolLimit
			post(func() {})
			return
		}
	}
}

// sayError says a model failure in the interface's language, through the
// formatter the app gave, or in the error's own words.
func sayError(opts SendOptions, err error) string {
	if opts.FormatError != nil {
		return opts.FormatError(err)
	}
	return err.Error()
}

// errorKind says why a tool call failed, in the terms the view uses.
func errorKind(err error) string {
	switch {
	case errors.Is(err, context.Canceled):
		return ErrorCanceled
	case errors.Is(err, permission.ErrDenied):
		return ErrorDenied
	case errors.Is(err, ErrDismissed):
		return ErrorDismissed
	}
	return ""
}

// pendingCall assembles the pieces of a streamed tool call.
type pendingCall struct {
	id, name, arguments strings.Builder
}

func (p *pendingCall) add(delta *ToolCallDelta) {
	if delta.ID != "" {
		p.id.Reset()
		p.id.WriteString(delta.ID)
	}
	if delta.Name != "" {
		p.name.WriteString(delta.Name)
	}
	if delta.Arguments != "" {
		p.arguments.WriteString(delta.Arguments)
	}
}

// orderedCalls returns the assembled calls in the order the model made them.
func orderedCalls(pending map[int]*pendingCall) []ToolCall {
	if len(pending) == 0 {
		return nil
	}
	maxIndex := -1
	for index := range pending {
		if index > maxIndex {
			maxIndex = index
		}
	}
	calls := make([]ToolCall, 0, len(pending))
	for index := 0; index <= maxIndex; index++ {
		call := pending[index]
		if call == nil {
			continue
		}
		id := call.id.String()
		if id == "" {
			id = "call_" + time.Now().Format("150405.000000")
		}
		name := strings.TrimSpace(call.name.String())
		arguments := strings.TrimSpace(call.arguments.String())
		if arguments == "" {
			arguments = "{}"
		}
		calls = append(calls, ToolCall{ID: id, Name: name, Arguments: arguments})
	}
	return calls
}
