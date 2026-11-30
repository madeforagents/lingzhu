package agent

import (
	"context"
	"encoding/json"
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
			position := len(conv.Messages)
			notice := conv.add(RoleNotice, text, true)
			emitMessage(opts, position, notice)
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
			textChanged := next.Text != instructions.Text
			instructions = next
			if change, changed := conv.observeInstructions(next); changed {
				addNotice(change)
			}
			if textChanged {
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
		reply, position := addReply(conv, opts)
		modelStep := NewStep(StepChat, reply.ID, opts.Request)
		if reply.Meta != nil {
			reply.Meta.StepID = modelStep.ID
		}
		emitStep(opts, modelStep)
		emitMessage(opts, position, reply)
		ch, err := model.Stream(ctx, messages, defs)
		if err != nil {
			if ctx.Err() == nil {
				reply.Err = sayError(opts, err)
				finishWithError(reply, err)
				modelStep.Fail(err)
				reply.PartsDone()
				emitStep(opts, modelStep)
				emitMessage(opts, position, reply)
				post(func() {})
			} else {
				modelStep.Cancel(ctx.Err())
				emitStep(opts, modelStep)
			}
			return
		}
		textPart := -1
		reasoningPart := -1
		pending := map[int]*pendingCall{}
		for chunk := range ch {
			if chunk.Err != nil {
				if ctx.Err() == nil {
					reply.Err = sayError(opts, chunk.Err)
					finishWithError(reply, chunk.Err)
					modelStep.Fail(chunk.Err)
					reply.PartsDone()
					emitStep(opts, modelStep)
					emitMessage(opts, position, reply)
					post(func() {})
				} else {
					modelStep.Cancel(ctx.Err())
					emitStep(opts, modelStep)
				}
				return
			}
			if chunk.Response != nil {
				mergeResponse(reply, chunk.Response)
				modelStep.MergeResponse(chunk.Response)
			}
			if chunk.Reasoning != "" {
				noteFirstToken(reply, modelStep)
				if reasoningPart < 0 {
					reply.Parts = append(reply.Parts, Part{Type: PartReasoning, Status: PartStreaming})
					reasoningPart = len(reply.Parts) - 1
					emitMessage(opts, position, reply)
				}
				reply.Parts[reasoningPart].Text += chunk.Reasoning
				post(func() {})
			}
			if chunk.Text != "" {
				noteFirstToken(reply, modelStep)
				if textPart < 0 {
					reply.Parts = append(reply.Parts, Part{Type: PartText, Status: PartStreaming})
					textPart = len(reply.Parts) - 1
					emitMessage(opts, position, reply)
				}
				reply.Text += chunk.Text
				reply.Parts[textPart].Text += chunk.Text
				post(func() {})
			}
			if chunk.ToolCall != nil {
				noteFirstToken(reply, modelStep)
				call := pending[chunk.ToolCall.Index]
				if call == nil {
					call = &pendingCall{}
					pending[chunk.ToolCall.Index] = call
				}
				call.add(chunk.ToolCall)
			}
		}
		if ctx.Err() != nil {
			modelStep.Cancel(ctx.Err())
			emitStep(opts, modelStep)
			finishCanceled(reply, ctx.Err())
			reply.PartsDone()
			emitMessage(opts, position, reply)
			return
		}
		modelStep.Complete()
		emitStep(opts, modelStep)
		if reasoningPart >= 0 {
			reply.Parts[reasoningPart].Status = PartDone
		}
		if textPart >= 0 {
			reply.Parts[textPart].Status = PartDone
		}
		emitMessage(opts, position, reply)
		calls := orderedCalls(pending)
		if len(calls) == 0 {
			reply.Finish()
			emitMessage(opts, position, reply)
			post(func() {})
			return
		}
		first := len(reply.Parts)
		started := time.Now().UnixMilli()
		for _, call := range calls {
			reply.Parts = append(reply.Parts, Part{
				Type:       PartTool,
				Status:     PartRunning,
				ToolCallID: call.ID,
				Tool:       call.Name,
				Input:      call.Arguments,
				StartedAt:  started,
			})
		}
		emitMessage(opts, position, reply)
		post(func() {})
		if opts.Tools == nil {
			now := time.Now().UnixMilli()
			for i := range calls {
				part := &reply.Parts[first+i]
				part.Status = PartError
				part.Error = "no tools are available"
				part.ErrorKind = ErrorNoTools
				part.CompletedAt = now
				emitMessage(opts, position, reply)
				post(func() {})
			}
		} else {
			// The calls run at once, as opencode runs them, and hand their
			// results back to this goroutine, which owns the message.
			updates := make(chan toolUpdate, 64)
			results := make(chan toolOutcome, len(calls))
			for index, call := range calls {
				go func(index int, call ToolCall) {
					callCtx := WithToolProgress(ctx, func(progress ToolProgress) {
						select {
						case updates <- toolUpdate{index: index, progress: progress}:
						default:
							// A report the loop has no room for is dropped;
							// the result carries the rest.
						}
					})
					result, err := opts.Tools.Execute(callCtx, call)
					results <- toolOutcome{index: index, result: result, err: err}
				}(index, call)
			}
			var lastPost time.Time
			var outcome toolOutcome
			for settled := 0; settled < len(calls); {
				select {
				case update := <-updates:
					part := &reply.Parts[first+update.index]
					if part.Status != PartRunning {
						continue
					}
					if update.progress.Output != "" {
						part.Output = update.progress.Output
					}
					if update.progress.Diff != "" {
						part.Diff = update.progress.Diff
					}
					// Progress redraws without saving; the settled part saves
					// the whole output.
					if now := time.Now(); lastPost.IsZero() || now.Sub(lastPost) >= toolProgressInterval {
						lastPost = now
						post(func() {})
					}
				case outcome = <-results:
					settled++
					if ctx.Err() != nil {
						// The reply stopped as this call settled; its result
						// is no longer wanted.
						cancelRunningParts(reply, first, len(calls), ctx.Err())
						finishCanceled(reply, ctx.Err())
						emitMessage(opts, position, reply)
						post(func() {})
						return
					}
					part := &reply.Parts[first+outcome.index]
					if outcome.err != nil {
						part.Status = PartError
						part.Error = outcome.err.Error()
						part.ErrorKind = errorKind(outcome.err)
					} else {
						part.Status = PartDone
						part.Output = outcome.result.Output
						part.Diff = outcome.result.Diff
						part.OutputPath = outcome.result.OutputPath
						part.Truncated = outcome.result.Truncated
					}
					part.CompletedAt = time.Now().UnixMilli()
					emitMessage(opts, position, reply)
					post(func() {})
				case <-ctx.Done():
					cancelRunningParts(reply, first, len(calls), ctx.Err())
					finishCanceled(reply, ctx.Err())
					emitMessage(opts, position, reply)
					post(func() {})
					return
				}
			}
		}
		reply.SyncParts()
		reply.Finish()
		emitMessage(opts, position, reply)
		post(func() {})
		if step == maxToolSteps-1 {
			last, lastPosition := addReply(conv, opts)
			last.Err = ErrToolLimit
			if last.Meta != nil {
				last.Meta.Finish = "error"
				last.Meta.Error = &MessageError{Kind: "tool_limit", Message: ErrToolLimit}
			}
			last.Finish()
			emitMessage(opts, lastPosition, last)
			post(func() {})
			return
		}
	}
}

// addReply starts an assistant message and records the model call behind it.
func addReply(conv *Conversation, opts SendOptions) (*Message, int) {
	position := len(conv.Messages)
	reply := conv.add(RoleAssistant, "", false)
	reply.Meta = &MessageMeta{
		Provider:        opts.Request.Provider,
		Model:           opts.Request.Model,
		ReasoningEffort: opts.Request.ReasoningEffort,
		CreatedAt:       time.Now().UnixMilli(),
	}
	return reply, position
}

// emitMessage hands a saved-copy of a message to the app at a part boundary.
func emitMessage(opts SendOptions, position int, message *Message) {
	if opts.OnMessage != nil {
		opts.OnMessage(position, message.Snapshot())
	}
}

// emitStep hands a saved-copy of a model call to the app.
func emitStep(opts SendOptions, step *Step) {
	if opts.OnStep != nil {
		opts.OnStep(step.Snapshot())
	}
}

// noteFirstToken records when the provider first sent content for a reply.
func noteFirstToken(m *Message, step *Step) {
	now := time.Now().UnixMilli()
	if m.Meta != nil && m.Meta.FirstTokenAt == 0 {
		m.Meta.FirstTokenAt = now
	}
	step.NoteFirstToken()
}

// mergeResponse records what the service said about a streamed reply.
func mergeResponse(m *Message, response *ResponseMeta) {
	if m.Meta == nil {
		return
	}
	if response.ID != "" {
		m.Meta.ResponseID = response.ID
	}
	if response.Model != "" {
		m.Meta.ResponseModel = response.Model
	}
	if response.Finish != "" {
		m.Meta.Finish = response.Finish
	}
	if response.RawFinish != "" {
		m.Meta.RawFinish = response.RawFinish
	}
	if response.Tokens != nil {
		m.Meta.Tokens = mergeTokens(m.Meta.Tokens, response.Tokens)
	}
	if response.Native != nil {
		if encoded, err := json.Marshal(response.Native); err == nil {
			m.Meta.Native = encoded
		}
	}
}

// mergeTokens keeps every count a provider reported, even when it spread
// them over more than one stream event.
func mergeTokens(current, next *TokenUsage) *TokenUsage {
	if next == nil {
		return current
	}
	if current == nil {
		copied := *next
		return &copied
	}
	if next.Input != 0 {
		current.Input = next.Input
	}
	if next.Output != 0 {
		current.Output = next.Output
	}
	if next.Reasoning != 0 {
		current.Reasoning = next.Reasoning
	}
	if next.CacheRead != 0 {
		current.CacheRead = next.CacheRead
	}
	if next.CacheWrite != 0 {
		current.CacheWrite = next.CacheWrite
	}
	return current
}

// modelError is an error that can describe itself for the database.
type modelError interface {
	MessageError() MessageError
}

// finishWithError stores why a model call failed and marks the reply whole.
func finishWithError(m *Message, err error) {
	if m.Meta != nil {
		m.Meta.Error = messageErrorOf(err)
		if m.Meta.Finish == "" {
			m.Meta.Finish = "error"
		}
	}
	m.Finish()
}

// messageErrorOf describes an error for a message or step record.
func messageErrorOf(err error) *MessageError {
	if described, ok := err.(modelError); ok {
		failure := described.MessageError()
		return &failure
	}
	return &MessageError{Kind: "error", Message: err.Error()}
}

// finishCanceled marks a reply the user stopped.
func finishCanceled(m *Message, err error) {
	if m.Meta != nil {
		m.Meta.Error = &MessageError{Kind: ErrorCanceled, Message: err.Error()}
	}
	m.Finish()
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

// toolProgressInterval is how often a running tool's progress redraws the
// view. The settled result always draws once more.
const toolProgressInterval = 100 * time.Millisecond

// toolUpdate is a running call's progress so far, from the tool's goroutine.
type toolUpdate struct {
	index    int
	progress ToolProgress
}

// toolOutcome is one parallel call's result, handed back to the run goroutine
// that owns the message.
type toolOutcome struct {
	index  int
	result ToolResult
	err    error
}

// cancelRunningParts marks the calls still running when a stop settles, so a
// reply stopped mid-step leaves no part that looks busy.
func cancelRunningParts(m *Message, first, count int, err error) {
	now := time.Now().UnixMilli()
	for i := 0; i < count; i++ {
		part := &m.Parts[first+i]
		if part.Status != PartRunning {
			continue
		}
		part.Status = PartError
		part.Error = err.Error()
		part.ErrorKind = ErrorCanceled
		part.CompletedAt = now
	}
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
