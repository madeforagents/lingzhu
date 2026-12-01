package agent

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// compactKeepShare is the share of the request budget kept verbatim beside the summary.
	compactKeepShare = 3
	// compactKeepMax bounds the tokens kept verbatim beside the summary.
	compactKeepMax = 15_000
	// compactKeepMin is the least the summary keeps when the budget allows.
	compactKeepMin = 1_000
	// compactMaxSummaryChars bounds what a model may write back.
	compactMaxSummaryChars = 24_000
	// compactMaxTranscriptChars bounds the text sent to the summarizer.
	compactMaxTranscriptChars = 48_000
	// compactMessageChars bounds one message in the summarizer's prompt.
	compactMessageChars = 4_000
	// requestToolResultChars bounds one tool result sent to the model when compaction cannot free enough room.
	requestToolResultChars = 4_000
	// requestToolResultRetryChars bounds one tool result when an overflow retry has to make room.
	requestToolResultRetryChars = 800
	// summaryContinuation replaces a summarized last user message, so a request still starts with a user turn.
	summaryContinuation = "The earlier conversation is summarized above. Continue from the latest step."
)

// overflowShrinkPercents is how far each retry aims below the request a provider refused as too long.
var overflowShrinkPercents = []int{85, 70, 50, 35}

// compactionPrompt tells the model what a summary must preserve.
const compactionPrompt = `You compact a coding-agent conversation so it can continue in a smaller context window. Summarize the user's goals and latest request, decisions made, files read or changed, commands run and their important output, unresolved problems, and the next steps. Keep paths, identifiers, and exact values that matter. Reply with only the summary, in under 800 words.`

// estimateTokens approximates a text's token count: ASCII bytes count four to a token, and other characters count one each.
func estimateTokens(text string) int {
	ascii := 0
	other := 0
	for _, r := range text {
		if r < 128 {
			ascii++
		} else {
			other++
		}
	}
	return other + (ascii+3)/4
}

// estimateMessagesTokens estimates a model request, including tool schemas and the per-message overhead providers add.
func estimateMessagesTokens(messages []Message, tools []ToolDef) int {
	total := 0
	for _, tool := range tools {
		total += estimateTokens(tool.Name) + estimateTokens(tool.Description) + estimateTokens(string(tool.Parameters)) + 8
	}
	for _, m := range messages {
		total += 4 + estimateTokens(m.Text)
		for _, call := range m.ToolCalls {
			total += estimateTokens(call.Name) + estimateTokens(call.Arguments) + 4
		}
	}
	return total
}

// contextBudget is the room a request may use, keeping the model's output and a safety margin free.
func (conv *Conversation) contextBudget(opts SendOptions) int {
	if opts.ContextWindow <= 0 {
		return 0
	}
	output := opts.MaxOutput
	if output <= 0 {
		output = 4096
	}
	if output > opts.ContextWindow/2 {
		output = opts.ContextWindow / 2
	}
	budget := opts.ContextWindow - output
	reserve := budget / 8
	if reserve > 16_384 {
		reserve = 16_384
	}
	if reserve < 1024 {
		reserve = 1024
	}
	if budget <= reserve+1024 {
		return max(256, budget/2)
	}
	return budget - reserve
}

// requestTokens estimates what the next request carries: a measured prompt when the provider reported one, plus an estimate of what came after it.
func (conv *Conversation) requestTokens(messages []Message, tools []ToolDef, opts SendOptions) int {
	anchor := -1
	for i := len(messages) - 1; i >= 0; i-- {
		m := messages[i]
		if m.Role != RoleAssistant || m.Meta == nil || m.Meta.Tokens == nil {
			continue
		}
		if opts.Request.Provider != "" && m.Meta.Provider != "" && m.Meta.Provider != opts.Request.Provider {
			continue
		}
		if opts.Request.Model != "" && m.Meta.Model != "" && m.Meta.Model != opts.Request.Model {
			continue
		}
		anchor = i
		break
	}
	if anchor < 0 {
		return estimateMessagesTokens(messages, tools)
	}
	usage := messages[anchor].Meta.Tokens
	measured := promptTokens(usage)
	if measured <= 0 {
		return estimateMessagesTokens(messages, tools)
	}
	// The next request replays the assistant reply, whose size the provider counted as output.
	total := measured + usage.Output + usage.Reasoning
	return total + estimateMessagesTokens(messages[anchor+1:], nil)
}

// promptTokens is the prompt size a provider reported, counting cache reads only when the input leaves them out.
func promptTokens(usage *TokenUsage) int {
	if usage == nil {
		return 0
	}
	prompt := usage.Input
	if usage.CacheRead > usage.Input {
		prompt += usage.CacheRead + usage.CacheWrite
	}
	return prompt
}

// messageCost estimates one stored message's share of a request.
func messageCost(m *Message) int {
	total := 4 + estimateTokens(m.Text)
	for _, call := range m.ToolCalls {
		total += estimateTokens(call.Name) + estimateTokens(call.Arguments) + 4
	}
	return total
}

// compactKeepTokens is how much recent history stays verbatim beside the summary.
func compactKeepTokens(budget int) int {
	keep := budget / compactKeepShare
	if keep > compactKeepMax {
		keep = compactKeepMax
	}
	if keep < compactKeepMin {
		keep = compactKeepMin
	}
	if keep > budget/2 {
		keep = budget / 2
	}
	if keep < 1 {
		keep = 1
	}
	return keep
}

// overflowTarget is the request size an overflow retry aims for, as a share of the refused request.
func overflowTarget(current, attempt int) int {
	if current <= 0 || attempt < 1 {
		return 0
	}
	if attempt > len(overflowShrinkPercents) {
		attempt = len(overflowShrinkPercents)
	}
	target := current * overflowShrinkPercents[attempt-1] / 100
	if target < 256 {
		target = 256
	}
	return target
}

// fitMessages caps tool results when a single turn is too large to compact. The stored conversation keeps the full text.
func fitMessages(messages []Message, tools []ToolDef, budget int) []Message {
	return fitMessagesWithin(messages, tools, budget, requestToolResultChars)
}

// fitMessagesWithin caps tool results at limit characters when a request over budget cannot be compacted further.
func fitMessagesWithin(messages []Message, tools []ToolDef, budget, limit int) []Message {
	if budget <= 0 {
		return messages
	}
	if limit >= requestToolResultChars && estimateMessagesTokens(messages, tools) <= budget {
		return messages
	}
	if limit <= 0 {
		limit = requestToolResultChars
	}
	out := append([]Message(nil), messages...)
	for i := range out {
		if out[i].Role != RoleTool || utf8.RuneCountInString(out[i].Text) <= limit {
			continue
		}
		out[i].Text = clipRunes(out[i].Text, limit) + "\n(tool output shortened to fit the context)"
	}
	return out
}

// compactIfNeeded summarizes older turns when the request would exceed the model's budget. It reports whether it changed the conversation.
func (conv *Conversation) compactIfNeeded(ctx context.Context, opts SendOptions, prompt string, tools []ToolDef, target int, post func(func())) bool {
	budget := conv.contextBudget(opts)
	if target > 0 && (budget <= 0 || target < budget) {
		budget = target
	}
	if budget <= 0 || opts.Model == nil || conv.requestTokens(conv.history(prompt), tools, opts) <= budget {
		return false
	}
	conv.Compacting = true
	if post != nil {
		post(func() {})
	}
	defer func() {
		conv.Compacting = false
		if post != nil {
			post(func() {})
		}
	}()

	changed := false
	keep := compactKeepTokens(budget)
	for attempt := 0; attempt < 3; attempt++ {
		use := keep >> attempt
		if use < 500 {
			use = 500
		}
		compacted, possible := conv.compact(ctx, opts, budget, use)
		if !possible {
			continue
		}
		if !compacted {
			break
		}
		changed = true
		conv.ContextTokens = conv.requestTokens(conv.history(prompt), tools, opts)
		if post != nil {
			post(func() {})
		}
		if conv.ContextTokens <= budget {
			break
		}
	}
	return changed
}

// compact summarizes the messages before the recent tail. possible is false when there is nothing old enough to summarize.
func (conv *Conversation) compact(ctx context.Context, opts SendOptions, budget, keep int) (compacted, possible bool) {
	cutoff := cutoffForBudget(conv.Messages, conv.SummaryCutoff, keep)
	if cutoff <= conv.SummaryCutoff {
		return false, false
	}
	transcript := conv.compactionTranscript(cutoff, budget)
	if strings.TrimSpace(transcript) == "" {
		return false, false
	}
	modelStep := NewStep(StepCompaction, 0, opts.Request)
	emitStep(opts, modelStep)
	messages := []Message{
		{Role: RoleSystem, Text: compactionPrompt},
		{Role: RoleUser, Text: transcript},
	}
	ch, err := opts.Model.Stream(ctx, messages, nil)
	if err != nil {
		modelStep.Fail(err)
		emitStep(opts, modelStep)
		return false, true
	}
	var summary strings.Builder
	for chunk := range ch {
		if chunk.Response != nil {
			modelStep.MergeResponse(chunk.Response)
		}
		if chunk.Text != "" {
			modelStep.NoteFirstToken()
			summary.WriteString(chunk.Text)
		}
		if chunk.Err != nil {
			if ctx.Err() != nil {
				modelStep.Cancel(ctx.Err())
			} else {
				modelStep.Fail(chunk.Err)
			}
			emitStep(opts, modelStep)
			return false, true
		}
		if ctx.Err() != nil {
			modelStep.Cancel(ctx.Err())
			emitStep(opts, modelStep)
			return false, true
		}
	}
	modelStep.Complete()
	emitStep(opts, modelStep)
	text := strings.TrimSpace(summary.String())
	if text == "" {
		return false, true
	}
	conv.Summary = clipRunes(text, compactMaxSummaryChars)
	conv.SummaryCutoff = cutoff
	conv.UpdatedAt = time.Now()
	return true, true
}

// cutoffForBudget returns the ID of the last message summarized, keeping the newest tail within keep tokens.
func cutoffForBudget(messages []*Message, after uint64, keep int) uint64 {
	end := len(messages)
	for end > 0 && messages[end-1].ID <= after {
		end--
	}
	if end <= 0 {
		return after
	}
	latestUser := -1
	for i := end - 1; i >= 0; i-- {
		if messages[i].ID <= after {
			break
		}
		if messages[i].Role == RoleUser {
			latestUser = i
			break
		}
	}
	if latestUser < 0 {
		return after
	}
	total := 0
	for i := latestUser; i < end; i++ {
		total += messageCost(messages[i])
	}
	if latestUser > 0 {
		start := latestUser
		for i := latestUser - 1; i > 0; i-- {
			m := messages[i]
			if m.ID <= after {
				break
			}
			cost := messageCost(m)
			if total+cost > keep {
				break
			}
			total += cost
			if m.Role == RoleUser {
				start = i
			}
		}
		return messages[start-1].ID
	}
	if total <= keep {
		return after
	}
	best := -1
	sum := 0
	for i := end - 1; i > 0; i-- {
		m := messages[i]
		cost := messageCost(m)
		if best >= 0 && sum+cost > keep {
			break
		}
		sum += cost
		if m.Role == RoleAssistant {
			best = i
		}
	}
	if best <= 0 {
		return after
	}
	return messages[best-1].ID
}

// compactionTranscript builds the previous summary and the old messages for the summarizer, bounded to what its own request can carry.
func (conv *Conversation) compactionTranscript(cutoff uint64, budget int) string {
	var base strings.Builder
	if conv.Summary != "" {
		base.WriteString("Previous summary (keep what still matters):\n")
		base.WriteString(conv.Summary)
		base.WriteString("\n\n")
	}
	var body strings.Builder
	for _, m := range conv.Messages {
		if m.ID <= conv.SummaryCutoff {
			continue
		}
		if m.ID > cutoff {
			break
		}
		body.WriteString(renderForSummary(m))
		body.WriteString("\n")
	}
	limit := budget * 2
	if limit > compactMaxTranscriptChars {
		limit = compactMaxTranscriptChars
	}
	if limit < 8_000 {
		limit = 8_000
	}
	room := limit - base.Len()
	if room < 2_000 {
		room = 2_000
	}
	text := body.String()
	if len(text) > room {
		text = "(earlier messages omitted)\n" + tailRunes(text, room)
	}
	base.WriteString("Messages to fold into the summary:\n")
	base.WriteString(text)
	return base.String()
}

// renderForSummary writes one message in the compact, readable form the summarizer sees.
func renderForSummary(m *Message) string {
	role := "assistant"
	switch m.Role {
	case RoleUser:
		role = "user"
	case RoleSystem, RoleNotice:
		role = "system"
	case RoleTool:
		role = "tool"
	}
	var b strings.Builder
	b.WriteString(role)
	b.WriteString(": ")
	b.WriteString(clipRunes(strings.TrimSpace(m.Text), compactMessageChars))
	for _, call := range m.ToolCalls {
		fmt.Fprintf(&b, "\n  call %s(%s)", call.Name, clipRunes(call.Arguments, 1_000))
	}
	for _, part := range m.Parts {
		if part.Type != PartTool {
			continue
		}
		if part.Input != "" {
			fmt.Fprintf(&b, "\n  tool %s input: %s", part.Tool, clipRunes(part.Input, 1_000))
		}
		if part.Output != "" {
			fmt.Fprintf(&b, "\n  tool %s result: %s", part.Tool, clipRunes(part.Output, compactMessageChars))
		}
		if part.Error != "" {
			fmt.Fprintf(&b, "\n  tool %s error: %s", part.Tool, clipRunes(part.Error, 1_000))
		}
	}
	return b.String()
}

// clipRunes keeps at most max runes of a text.
func clipRunes(text string, max int) string {
	if max <= 0 || utf8.RuneCountInString(text) <= max {
		return text
	}
	runes := []rune(text)
	return string(runes[:max]) + "…"
}

// tailRunes keeps the last max runes of a text.
func tailRunes(text string, max int) string {
	if max <= 0 || len(text) <= max {
		return text
	}
	start := len(text) - max
	for start < len(text) && !utf8.RuneStart(text[start]) {
		start++
	}
	return text[start:]
}
