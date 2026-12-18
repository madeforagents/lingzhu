package agent

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"lingzhu/internal/assistant/permission"
)

// run streams one reply, runs its calls at once, asks again after tools, and clears running before OnFinish.
func (conv *Conversation) run(ctx context.Context, opts SendOptions) {
	if opts.OnFinish != nil {
		defer opts.OnFinish()
	}
	defer func() {
		conv.toolActive.Store(false)
		conv.stopping.Store(false)
		conv.running.Store(false)
		conv.PublishView()
	}()
	post := opts.Post
	if post == nil {
		post = func(func()) {}
	}
	postView := func() {
		conv.PublishView()
		post(func() {})
	}
	model := opts.Model
	var defs []ToolDef
	refreshDefs := func() {
		if opts.Tools == nil {
			defs = nil
			return
		}
		defs = opts.Tools.Tools()
	}
	refreshDefs()
	addNotice := func(text string) {
		if strings.TrimSpace(text) == "" {
			return
		}
		position := len(conv.Messages)
		notice := conv.add(RoleNotice, text, true)
		emitMessage(opts, position, notice)
		postView()
	}
	noteInstructions := func(change InstructionChange) {
		if opts.InstructionsNotice != nil {
			addNotice(opts.InstructionsNotice(change))
		}
	}
	noteToolCatalog := func(change ToolCatalogChange) {
		if opts.ToolCatalogNotice != nil {
			addNotice(opts.ToolCatalogNotice(change))
		}
	}
	var instructions InstructionSnapshot
	if opts.Instructions != nil {
		instructions = opts.Instructions()
		if instructions.Digests != nil {
			if conv.InstructionDigests == nil {
				conv.InstructionsBase = instructions.Text
				conv.InstructionsText = instructions.Text
			} else {
				if conv.InstructionsBase == "" && conv.InstructionsText == "" && instructions.Text != "" {
					conv.InstructionsBase = instructions.Text
				}
				conv.InstructionsText = instructions.Text
			}
		}
	}
	if change, changed := conv.observeInstructions(instructions); changed {
		noteInstructions(change)
	}
	var catalog ToolCatalogSnapshot
	if opts.ToolCatalog != nil {
		catalog = opts.ToolCatalog()
	}
	if change, changed := conv.observeToolCatalog(catalog); changed {
		noteToolCatalog(change)
	}
	if !conv.skillsSeeded {
		if conv.SkillsBase != "" || conv.SkillsText != "" {
			conv.SkillsText = opts.Skills
		} else if opts.Skills != "" {
			conv.SkillsBase = opts.Skills
			conv.SkillsText = opts.Skills
		}
		conv.skillsSeeded = true
	} else {
		conv.SkillsText = opts.Skills
	}
	prompt := withEnvSecrets(withSkills(systemPromptCatalog(conv.Workspace, defs, conv.InstructionsBase, opts.Plan, opts.MCPInstructions, catalog.Groups), conv.SkillsBase), opts.Secrets)
	for step := 0; ; step++ {
		if ctx.Err() != nil {
			return
		}
		if step > 0 {
			refreshDefs()
			steered := false
			for _, text := range conv.takeSteers() {
				sent := conv.add(RoleUser, text, true)
				conv.UpdatedAt = time.Now()
				emitMessage(opts, len(conv.Messages)-1, sent)
				steered = true
			}
			if steered {
				postView()
			}
			if opts.Instructions != nil {
				next := opts.Instructions()
				if next.Digests != nil {
					instructions = next
					conv.InstructionsText = next.Text
					if change, changed := conv.observeInstructions(next); changed {
						noteInstructions(change)
					}
				}
			}
			if opts.ToolCatalog != nil {
				next := opts.ToolCatalog()
				if change, changed := conv.observeToolCatalog(next); changed {
					noteToolCatalog(change)
				}
			}
		}
		textPart := -1
		reasoningPart := -1
		var pending map[int]*pendingCall
		var (
			reply          *Message
			position       int
			modelStep      *Step
			overflow       int
			mediaRetries   int
			retryAttempt   int
			timeoutRetries int
			retryStream    bool
		)
		tryRetry := func(err error, reply *Message, position int, modelStep *Step) (retried, canceled bool) {
			if !noReplyContent(reply) || retryAttempt >= maxModelRetries {
				return false, false
			}
			hint, ok := retryHintOf(err)
			if !ok || hint.Timeout && timeoutRetries >= maxTimeoutRetries {
				return false, false
			}
			retryAttempt++
			if hint.Timeout {
				timeoutRetries++
			}
			modelStep.Fail(err)
			emitStep(opts, modelStep)
			delay := retryDelay(opts, retryAttempt, hint)
			noteRetry(reply, retryAttempt, err, opts, delay)
			emitMessage(opts, position, reply)
			postView()
			if !waitRetry(ctx, delay) {
				reply.Meta.Retry = nil
				reply.StopTools()
				finishCanceled(reply, ctx.Err())
				reply.PartsDone()
				emitMessage(opts, position, reply)
				postView()
				return false, true
			}
			return true, false
		}
		tryMediaRetry := func(err error, reply *Message, position int, modelStep *Step, messages []Message) bool {
			if !noReplyContent(reply) || mediaRetries >= maxMediaRetries || !conv.tightenMediaBudget(opts.MediaBudget, messages) {
				return false
			}
			mediaRetries++
			modelStep.Fail(err)
			emitStep(opts, modelStep)
			noteRetry(reply, mediaRetries, err, opts, 0)
			emitMessage(opts, position, reply)
			postView()
			return true
		}
		for {
			messages := conv.historyFor(prompt, opts.MediaBudget)
			conv.ContextTokens = conv.requestTokens(messages, defs, opts)
			postView()
			if conv.compactIfNeeded(ctx, opts, prompt, defs, 0, postView) {
				messages = conv.historyFor(prompt, opts.MediaBudget)
				conv.ContextTokens = conv.requestTokens(messages, defs, opts)
				postView()
			}
			budget := conv.contextBudget(opts)
			if overflow > 0 {
				budget = overflowTarget(conv.ContextTokens, overflow)
				messages = fitMessagesWithin(messages, defs, budget, requestToolResultRetryChars)
			} else {
				messages = fitMessages(messages, defs, budget)
			}
			conv.ContextTokens = conv.requestTokens(messages, defs, opts)
			postView()
			if reply == nil {
				reply, position = addReply(conv, opts)
			} else {
				resetReply(reply, opts)
			}
			textPart = -1
			reasoningPart = -1
			pending = map[int]*pendingCall{}
			modelStep = NewStep(StepChat, reply.ID, opts.Request)
			if reply.Meta != nil {
				reply.Meta.StepID = modelStep.ID
			}
			emitStep(opts, modelStep)
			emitMessage(opts, position, reply)
			ch, err := model.Stream(ctx, messages, defs)
			if err != nil {
				if ctx.Err() == nil && errors.Is(err, ErrMediaLimit) && tryMediaRetry(err, reply, position, modelStep, messages) {
					continue
				}
				if ctx.Err() == nil && overflow < len(overflowShrinkPercents) && errors.Is(err, ErrContextOverflow) {
					modelStep.Fail(err)
					emitStep(opts, modelStep)
					noteRetry(reply, overflow+1, err, opts, 0)
					emitMessage(opts, position, reply)
					postView()
					if conv.compactIfNeeded(ctx, opts, prompt, defs, overflowTarget(conv.ContextTokens, overflow+1), postView) {
						overflow++
						continue
					}
				}
				if retried, canceled := tryRetry(err, reply, position, modelStep); retried {
					continue
				} else if canceled {
					return
				}
				if ctx.Err() == nil {
					reply.Err = sayError(opts, err)
					finishWithError(reply, err)
					modelStep.Fail(err)
					reply.FailTools(reply.Err)
					reply.PartsDone()
					emitStep(opts, modelStep)
					emitMessage(opts, position, reply)
					postView()
				} else {
					modelStep.Cancel(ctx.Err())
					emitStep(opts, modelStep)
					reply.StopTools()
					finishCanceled(reply, ctx.Err())
					reply.PartsDone()
					emitMessage(opts, position, reply)
					postView()
				}
				return
			}
			if reply.Meta != nil && reply.Meta.Retry != nil {
				reply.Meta.Retry = nil
				emitMessage(opts, position, reply)
				postView()
			}
			retryStream = false
			for chunk := range ch {
				if chunk.Err != nil {
					if ctx.Err() == nil && errors.Is(chunk.Err, ErrMediaLimit) && tryMediaRetry(chunk.Err, reply, position, modelStep, messages) {
						retryStream = true
						break
					}
					if ctx.Err() == nil && overflow < len(overflowShrinkPercents) && errors.Is(chunk.Err, ErrContextOverflow) && noReplyContent(reply) {
						modelStep.Fail(chunk.Err)
						emitStep(opts, modelStep)
						noteRetry(reply, overflow+1, chunk.Err, opts, 0)
						emitMessage(opts, position, reply)
						postView()
						if conv.compactIfNeeded(ctx, opts, prompt, defs, overflowTarget(conv.ContextTokens, overflow+1), postView) {
							overflow++
							retryStream = true
							break
						}
					}
					if retried, canceled := tryRetry(chunk.Err, reply, position, modelStep); retried {
						retryStream = true
						break
					} else if canceled {
						return
					}
					if ctx.Err() == nil {
						reply.Err = sayError(opts, chunk.Err)
						finishWithError(reply, chunk.Err)
						modelStep.Fail(chunk.Err)
						reply.FailTools(reply.Err)
						reply.PartsDone()
						emitStep(opts, modelStep)
						emitMessage(opts, position, reply)
						postView()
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
						if textPart >= 0 {
							reply.Parts[textPart].Status = PartDone
							textPart = -1
						}
						reply.Parts = append(reply.Parts, Part{Type: PartReasoning, Status: PartStreaming})
						reasoningPart = len(reply.Parts) - 1
						emitMessage(opts, position, reply)
					}
					reply.Parts[reasoningPart].Text += chunk.Reasoning
					postView()
				}
				if chunk.Text != "" {
					noteFirstToken(reply, modelStep)
					if textPart < 0 {
						if reasoningPart >= 0 {
							reply.Parts[reasoningPart].Status = PartDone
							reasoningPart = -1
						}
						reply.Parts = append(reply.Parts, Part{Type: PartText, Status: PartStreaming})
						textPart = len(reply.Parts) - 1
						emitMessage(opts, position, reply)
					}
					reply.Text += chunk.Text
					reply.Parts[textPart].Text += chunk.Text
					postView()
				}
				if chunk.ToolCall != nil {
					noteFirstToken(reply, modelStep)
					call := pending[chunk.ToolCall.Index]
					if call == nil {
						call = &pendingCall{part: -1}
						pending[chunk.ToolCall.Index] = call
					}
					call.add(chunk.ToolCall)
					if call.part < 0 {
						reply.Parts = append(reply.Parts, Part{
							Type:       PartTool,
							Status:     PartStreaming,
							ToolCallID: call.id.String(),
							Tool:       call.name.String(),
							Input:      call.arguments.String(),
						})
						call.part = len(reply.Parts) - 1
						if textPart >= 0 {
							reply.Parts[textPart].Status = PartDone
						}
						if reasoningPart >= 0 {
							reply.Parts[reasoningPart].Status = PartDone
						}
						textPart = -1
						reasoningPart = -1
						emitMessage(opts, position, reply)
					}
					part := &reply.Parts[call.part]
					part.ToolCallID = call.id.String()
					part.Tool = call.name.String()
					part.Input = call.arguments.String()
					postView()
				}
			}
			if retryStream {
				continue
			}
			if ctx.Err() != nil {
				modelStep.Cancel(ctx.Err())
				emitStep(opts, modelStep)
				reply.StopTools()
				finishCanceled(reply, ctx.Err())
				reply.PartsDone()
				emitMessage(opts, position, reply)
				return
			}
			break
		}
		if reply.Meta != nil && reply.Meta.Finish == "content-filter" {
			modelStep.Fail(ErrContentFilter)
			emitStep(opts, modelStep)
			reply.Err = sayError(opts, ErrContentFilter)
			finishWithError(reply, ErrContentFilter)
			reply.FailTools(reply.Err)
			reply.PartsDone()
			emitMessage(opts, position, reply)
			postView()
			return
		}
		if reply.Meta != nil && reply.Meta.Finish == "length" {
			modelStep.Fail(ErrOutputLimit)
			emitStep(opts, modelStep)
			message := sayError(opts, ErrOutputLimit)
			failOutputLimitParts(reply, message)
			reply.Err = message
			finishWithError(reply, ErrOutputLimit)
			reply.PartsDone()
			emitMessage(opts, position, reply)
			postView()
			return
		}
		modelStep.Complete()
		priceStep(opts, modelStep)
		if reply.Meta != nil {
			reply.Meta.Cost += modelStep.Cost
		}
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
			postView()
			return
		}
		started := time.Now().UnixMilli()
		for _, call := range calls {
			part := &reply.Parts[call.part]
			part.Status = PartRunning
			part.Dispatched = true
			part.ToolCallID = call.ID
			part.Tool = call.Name
			part.Input = call.Arguments
			part.StartedAt = started
		}
		emitMessage(opts, position, reply)
		postView()
		if opts.Tools == nil {
			now := time.Now().UnixMilli()
			for _, call := range calls {
				part := &reply.Parts[call.part]
				part.Status = PartError
				part.Error = "no tools are available"
				part.ErrorKind = ErrorNoTools
				part.CompletedAt = now
				emitMessage(opts, position, reply)
				postView()
			}
		} else {
			conv.toolActive.Store(true)
			updates := make(chan toolUpdate, 64)
			results := make(chan toolOutcome, len(calls))
			toolCtx, cancelTools := context.WithCancel(ctx)
			for index, call := range calls {
				go func(index int, call ToolCall) {
					callCtx := WithToolProgress(toolCtx, func(progress ToolProgress) {
						select {
						case updates <- toolUpdate{index: index, progress: progress}:
						default:
						}
					})
					result, err := opts.Tools.Execute(callCtx, call)
					results <- toolOutcome{index: index, result: result, err: err}
				}(index, call.ToolCall)
			}
			var lastPost time.Time
			var outcome toolOutcome
			for settled := 0; settled < len(calls); {
				select {
				case update := <-updates:
					part := &reply.Parts[calls[update.index].part]
					if part.Status != PartRunning {
						continue
					}
					if update.progress.Output != "" {
						part.Output = update.progress.Output
					}
					if update.progress.Diff != "" {
						part.Diff = update.progress.Diff
					}
					if now := time.Now(); lastPost.IsZero() || now.Sub(lastPost) >= toolProgressInterval {
						lastPost = now
						postView()
					}
				case outcome = <-results:
					settled++
					if ctx.Err() != nil {
						cancelTools()
						conv.toolActive.Store(false)
						cancelRunningParts(reply, ctx.Err())
						finishCanceled(reply, ctx.Err())
						emitMessage(opts, position, reply)
						postView()
						return
					}
					part := &reply.Parts[calls[outcome.index].part]
					if outcome.err != nil {
						cancelTools()
						part.Status = PartError
						part.Error = outcome.err.Error()
						part.ErrorKind = errorKind(outcome.err)
					} else {
						part.Status = PartDone
						part.Output = outcome.result.Output
						part.Diff = outcome.result.Diff
						part.OutputID = outcome.result.OutputID
						part.Truncated = outcome.result.Truncated
						part.Image = outcome.result.Image
						part.Images = nil
						if len(outcome.result.Images) > 0 {
							part.Image = outcome.result.Images[0]
							if len(outcome.result.Images) > 1 {
								part.Images = append([]string(nil), outcome.result.Images[1:]...)
							}
						}
						part.Loaded = append([]string(nil), outcome.result.Loaded...)
					}
					part.CompletedAt = time.Now().UnixMilli()
					emitMessage(opts, position, reply)
					postView()
				case <-ctx.Done():
					cancelTools()
					conv.toolActive.Store(false)
					cancelRunningParts(reply, ctx.Err())
					finishCanceled(reply, ctx.Err())
					emitMessage(opts, position, reply)
					postView()
					return
				}
			}
			cancelTools()
			conv.toolActive.Store(false)
		}
		reply.SyncParts()
		reply.Finish()
		emitMessage(opts, position, reply)
		postView()
	}
}

// addReply starts an assistant message and records the model call behind it.
func addReply(conv *Conversation, opts SendOptions) (*Message, int) {
	position := len(conv.Messages)
	reply := conv.add(RoleAssistant, "", false)
	reply.Meta = newMessageMeta(opts)
	return reply, position
}

// newMessageMeta records the model call a reply makes.
func newMessageMeta(opts SendOptions) *MessageMeta {
	return &MessageMeta{
		Provider:        opts.Request.Provider,
		Model:           opts.Request.Model,
		ReasoningEffort: opts.Request.ReasoningEffort,
		CreatedAt:       time.Now().UnixMilli(),
	}
}

// resetReply clears a reply refused before any content arrived, so the retry writes into the same message.
func resetReply(m *Message, opts SendOptions) {
	m.Text = ""
	m.Done = false
	m.Err = ""
	m.Parts = nil
	m.ToolCalls = nil
	m.ToolCallID = ""
	m.Meta = newMessageMeta(opts)
}

// noReplyContent reports whether a refused reply has nothing worth keeping.
func noReplyContent(m *Message) bool {
	return m.Text == "" && len(m.Parts) == 0 && len(m.ToolCalls) == 0
}

// emitMessage hands a saved-copy of a message to the app at a part boundary.
func emitMessage(opts SendOptions, position int, message *Message) {
	if opts.OnMessage != nil {
		opts.OnMessage(position, message.Snapshot())
	}
}

// withSkills appends the available-skills list to a system prompt.
func withSkills(prompt, skills string) string {
	if strings.TrimSpace(skills) == "" {
		return prompt
	}
	return prompt + "\n\n# Skills\nLoad a skill's full instructions with the skill tool when a task matches one:\n" + skills
}

// withEnvSecrets lists configured environment secret names and scopes for the prompt, never their values.
func withEnvSecrets(prompt, secrets string) string {
	if strings.TrimSpace(secrets) == "" {
		return prompt
	}
	return prompt + "\n\n# Environment secrets\nThese environment variables are configured and injected into shell commands automatically. Values are hidden; reference them by name in commands:\n" + secrets
}

// priceStep records what a finished model call cost, when the app can price its tokens.
func priceStep(opts SendOptions, step *Step) {
	if opts.Price != nil && step.Tokens != nil {
		step.Cost = opts.Price(step.Tokens)
	}
}

// emitStep hands a saved-copy of a model call to the app.
func emitStep(opts SendOptions, step *Step) {
	if opts.OnStep != nil {
		opts.OnStep(step.Snapshot())
	}
}

// noteRetry records that a refused request is being compacted and tried again after delay.
func noteRetry(m *Message, attempt int, err error, opts SendOptions, delay time.Duration) {
	if m.Meta == nil {
		return
	}
	retry := &MessageRetry{Attempt: attempt, Message: sayError(opts, err)}
	if delay > 0 {
		retry.At = time.Now().Add(delay).UnixMilli()
	}
	m.Meta.Retry = retry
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

// mergeTokens keeps every count a provider reported, even when it spread them over more than one stream event.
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
		m.Meta.Retry = nil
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
		m.Meta.Retry = nil
	}
	m.Finish()
}

// sayError says a model failure in the interface's language, through the formatter the app gave, or in the error's own words.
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

// toolProgressInterval is how often a running tool's progress redraws the view. The settled result always draws once more.
const toolProgressInterval = 100 * time.Millisecond

// toolUpdate is a running call's progress so far, from the tool's goroutine.
type toolUpdate struct {
	index    int
	progress ToolProgress
}

// toolOutcome is one parallel call's result, handed back to the run goroutine that owns the message.
type toolOutcome struct {
	index  int
	result ToolResult
	err    error
}

// failOutputLimitParts marks streamed tool calls a truncated reply never finished, so none of them runs.
func failOutputLimitParts(m *Message, message string) {
	now := time.Now().UnixMilli()
	for i := range m.Parts {
		part := &m.Parts[i]
		if part.Type != PartTool || (part.Status != PartStreaming && part.Status != PartRunning) {
			continue
		}
		part.Status = PartError
		part.Error = message
		part.ErrorKind = ErrorIncomplete
		part.Dispatched = false
		if part.CompletedAt == 0 {
			part.CompletedAt = now
		}
	}
}

// cancelRunningParts marks the calls still running when a stop settles, so a reply stopped mid-step leaves no part that looks busy.
func cancelRunningParts(m *Message, err error) {
	now := time.Now().UnixMilli()
	for i := range m.Parts {
		part := &m.Parts[i]
		if part.Type != PartTool || part.Status != PartRunning {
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
	part                int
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

// readyCall is an assembled tool call and the message part already showing it.
type readyCall struct {
	ToolCall
	part int
}

// orderedCalls returns the assembled calls in the order the model made them.
func orderedCalls(pending map[int]*pendingCall) []readyCall {
	if len(pending) == 0 {
		return nil
	}
	maxIndex := -1
	for index := range pending {
		if index > maxIndex {
			maxIndex = index
		}
	}
	calls := make([]readyCall, 0, len(pending))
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
		calls = append(calls, readyCall{ID: id, Name: name, Arguments: arguments, part: call.part})
	}
	return calls
}
