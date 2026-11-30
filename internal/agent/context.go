package agent

import (
	"context"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// compactKeepTurns is how many recent user turns stay verbatim when the
	// older history is summarized.
	compactKeepTurns = 6
	// compactMaxSummaryChars bounds what a model may write back.
	compactMaxSummaryChars = 24_000
	// compactMaxTranscriptChars bounds the text sent to the summarizer.
	compactMaxTranscriptChars = 48_000
	// compactMessageChars bounds one message in the summarizer's prompt.
	compactMessageChars = 4_000
	// requestToolResultChars bounds one tool result sent to the model when
	// compaction cannot free enough room.
	requestToolResultChars = 4_000
)

// compactionPrompt tells the model what a summary must preserve.
const compactionPrompt = `You compact a coding-agent conversation so it can continue in a smaller context window. Summarize the user's goals, decisions made, files read or changed, commands run and their important output, unresolved problems, and the next steps. Keep paths, identifiers, and exact values that matter. Reply with only the summary, in under 800 words.`

// estimateTokens approximates a text's token count: ASCII bytes count four
// to a token, and other characters count one each.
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

// estimateMessagesTokens estimates a model request, including tool schemas
// and the per-message overhead providers add.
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

// contextBudget is the room a request may use, keeping the model's output
// and a safety margin free.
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

// historyTokens estimates what the next request will carry.
func (conv *Conversation) historyTokens(prompt string, tools []ToolDef) int {
	return estimateMessagesTokens(conv.history(prompt), tools)
}

// fitMessages caps tool results when a single turn is too large to compact.
// The stored conversation keeps the full text.
func fitMessages(messages []Message, tools []ToolDef, budget int) []Message {
	if budget <= 0 || estimateMessagesTokens(messages, tools) <= budget {
		return messages
	}
	out := append([]Message(nil), messages...)
	for i := range out {
		if out[i].Role != RoleTool || utf8.RuneCountInString(out[i].Text) <= requestToolResultChars {
			continue
		}
		out[i].Text = clipRunes(out[i].Text, requestToolResultChars) + "\n(tool output shortened to fit the context)"
	}
	return out
}

// compactIfNeeded summarizes older turns when the request would exceed the
// model's budget. It reports whether it changed the conversation.
func (conv *Conversation) compactIfNeeded(ctx context.Context, opts SendOptions, prompt string, tools []ToolDef, post func(func())) bool {
	budget := conv.contextBudget(opts)
	if budget <= 0 || opts.Model == nil || conv.historyTokens(prompt, tools) <= budget {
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
	for attempt := 0; attempt < 3; attempt++ {
		keep := compactKeepTurns
		switch attempt {
		case 1:
			keep = 3
		case 2:
			keep = 1
		}
		compacted, possible := conv.compact(ctx, opts, budget, keep)
		if !possible {
			continue
		}
		if !compacted {
			break
		}
		changed = true
		conv.ContextTokens = conv.historyTokens(prompt, tools)
		if post != nil {
			post(func() {})
		}
		if conv.ContextTokens <= budget {
			break
		}
	}
	return changed
}

// compact summarizes the messages before the last keep user turns. possible
// is false when there is nothing old enough to summarize.
func (conv *Conversation) compact(ctx context.Context, opts SendOptions, budget, keep int) (compacted, possible bool) {
	cutoff := cutoffForTurns(conv.Messages, conv.SummaryCutoff, keep)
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

// cutoffForTurns returns the ID of the message before the last keep user
// turns after after. Zero means there is nothing old enough to summarize.
func cutoffForTurns(messages []*Message, after uint64, keep int) uint64 {
	if keep < 1 {
		keep = 1
	}
	start := -1
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].ID <= after {
			break
		}
		if messages[i].Role != RoleUser {
			continue
		}
		keep--
		if keep == 0 {
			start = i
			break
		}
	}
	if start <= 0 {
		return after
	}
	return messages[start-1].ID
}

// compactionTranscript builds the previous summary and the old messages for
// the summarizer, bounded to what its own request can carry.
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

// renderForSummary writes one message in the compact, readable form the
// summarizer sees.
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
