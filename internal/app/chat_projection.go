package app

import (
	"fmt"
	"path/filepath"
	"strings"

	"lingzhu/internal/agent"
	toolpkg "lingzhu/internal/tool"
)

// partRef is one visible part of a conversation, with the message that holds it.
type partRef struct {
	message *agent.Message
	index   int
	part    *agent.Part
}

// chatRowKind says what a row holds: a whole message, one text part, a run of activity, or the summary divider.
type chatRowKind uint8

const (
	chatRowMessage chatRowKind = iota
	chatRowText
	chatRowActivity
	chatRowCompaction
)

// activityKind says what a run of activity holds: calls and thoughts folded together, reads alone, or file changes alone.
type activityKind uint8

const (
	activityContext activityKind = iota
	activityRead
	activityFile
)

// Timeline styles: grouped folds a run of calls into one activity row, and separate lists reads and file changes on rows of their own.
const (
	timelineGrouped  = "grouped"
	timelineSeparate = "separate"
)

// chatRow is one row of the message list: a message, one text part of a reply, a run of the agent's thoughts and calls, or a summary divider.
type chatRow struct {
	key      any
	kind     chatRowKind
	activity activityKind
	gap      float32
	copy     bool
	message  *agent.Message
	parts    []partRef
}

// chatRowSignature hashes the message shape a row projection depends on, not text that grows in place.
func chatRowSignature(conv *agent.Conversation, separate bool) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	mix := func(value uint64) {
		h ^= value
		h *= prime64
	}
	if separate {
		mix(9)
	}
	mix(uint64(len(conv.Summary)))
	mix(conv.SummaryCutoff)
	for _, m := range conv.Messages {
		mix(m.ID)
		mix(uint64(m.Role))
		mix(uint64(len(m.Parts)))
		if m.Done {
			mix(4)
		}
		if m.Text != "" {
			mix(1)
		}
		if m.Err != "" {
			mix(2)
		}
		for i := range m.Parts {
			part := &m.Parts[i]
			mix(uint64(partKind(part.Type)))
			if part.Text != "" {
				mix(3)
			}
			if part.Type == agent.PartReasoning || part.Tool == "question" {
				mix(uint64(partStatus(part.Status)))
			}
			if part.Tool == "question" {
				mix(5)
			}
		}
	}
	return h
}

// partKind numbers a part type, so the signature mixes a stable value.
func partKind(kind string) uint8 {
	switch kind {
	case agent.PartText:
		return 1
	case agent.PartTool:
		return 2
	case agent.PartReasoning:
		return 3
	}
	return 4
}

// partStatus numbers a part status, so the signature mixes a stable value.
func partStatus(status string) uint8 {
	switch status {
	case agent.PartStreaming:
		return 1
	case agent.PartRunning:
		return 2
	case agent.PartDone:
		return 3
	case agent.PartError:
		return 4
	}
	return 5
}

// partJoinsActivity reports whether a part folds into the run of activity around it, as opencode's default timeline places thoughts and calls. Text and a question stand on their own rows.
func partJoinsActivity(part agent.Part) bool {
	switch part.Type {
	case agent.PartText:
		return false
	case agent.PartTool:
		return part.Tool != "question" || part.Status == agent.PartError
	}
	return true
}

// partActivity says which row a call belongs on in the separate timeline style: reads together, file changes together, everything else folded.
func partActivity(part agent.Part) activityKind {
	if part.Type != agent.PartTool {
		return activityContext
	}
	switch part.Tool {
	case "read":
		return activityRead
	case "edit", "write":
		return activityFile
	}
	return activityContext
}

// loadTimelineStyle reads how the timeline shows tool calls.
func (a *App) loadTimelineStyle() {
	if a.store == nil {
		return
	}
	style, err := a.store.LoadTimelineStyle()
	if err != nil {
		a.loadErr = a.text.ErrLoadSettings() + err.Error()
		return
	}
	if style == timelineSeparate {
		a.timelineStyle = timelineSeparate
	}
}

// setTimelineStyle shows tool calls the chosen way and remembers it.
func (a *App) setTimelineStyle(style string) {
	a.timelineStyle = style
	if a.store == nil {
		return
	}
	if err := a.store.SaveTimelineStyle(style); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
	}
}

// rowsFor projects the chosen conversation into list rows in the timeline style the user chose.
func (a *App) rowsFor(conv *agent.Conversation) []chatRow {
	return a.view.rowsFor(conv, a.timelineStyle == timelineSeparate)
}

// rowsFor projects conv's messages into list rows, reusing the last projection while their shape has not changed, so a long conversation is not projected again on every frame.
func (v *viewState) rowsFor(conv *agent.Conversation, separate bool) []chatRow {
	signature := chatRowSignature(conv, separate)
	if cached, ok := v.rows[conv.ID]; ok && cached.signature == signature {
		return cached.rows
	}
	rows := chatRows(conv, separate)
	v.rows[conv.ID] = &rowsCache{signature: signature, rows: rows}
	return rows
}

// chatRows groups adjacent thoughts and calls into runs, breaking them at text, questions, turns and summaries; separate also splits reads and edits.
func chatRows(conv *agent.Conversation, separate bool) []chatRow {
	messages := conv.Messages
	rows := make([]chatRow, 0, len(messages)+1)
	inserted := conv.Summary == ""
	var activity []partRef
	var kind activityKind

	flush := func() {
		if len(activity) == 0 {
			return
		}
		parts := activity
		groupKind := kind
		activity = nil
		kind = activityContext
		rows = append(rows, chatRow{
			key:      activityKey(conv, parts[0]),
			kind:     chatRowActivity,
			activity: groupKind,
			parts:    parts,
		})
	}
	insertCompaction := func() {
		if inserted {
			return
		}
		flush()
		rows = append(rows, chatRow{
			key:  fmt.Sprintf("%d:compaction:%d", conv.ID, conv.SummaryCutoff),
			kind: chatRowCompaction,
		})
		inserted = true
	}

	for i := 0; i < len(messages); i++ {
		if !inserted && messages[i].ID > conv.SummaryCutoff {
			insertCompaction()
		}
		message := messages[i]
		if !messageVisible(message) {
			continue
		}
		if message.Role != agent.RoleAssistant || message.Err != "" || !messagePartsVisible(message) {
			flush()
			rows = append(rows, chatRow{key: message.ID, kind: chatRowMessage, message: message})
			continue
		}
		for j := range message.Parts {
			part := &message.Parts[j]
			if partJoinsActivity(*part) {
				if part.Type == agent.PartReasoning && !reasoningVisible(*part) {
					continue
				}
				if separate && part.Type == agent.PartTool && part.Status == agent.PartError {
					flush()
					activity = []partRef{{message: message, index: j, part: part}}
					flush()
					continue
				}
				next := activityContext
				if separate {
					next = partActivity(*part)
				}
				if len(activity) > 0 && next != kind {
					flush()
				}
				if len(activity) == 0 {
					kind = next
				}
				activity = append(activity, partRef{message: message, index: j, part: part})
				continue
			}
			if part.Type == agent.PartText {
				if strings.TrimSpace(part.Text) == "" {
					continue
				}
				flush()
				rows = append(rows, chatRow{
					key:   fmt.Sprintf("%d:text:%d:%d", conv.ID, message.ID, j),
					kind:  chatRowText,
					parts: []partRef{{message: message, index: j, part: part}},
				})
				continue
			}
			flush()
			ref := partRef{message: message, index: j, part: part}
			rows = append(rows, chatRow{
				key:   activityKey(conv, ref),
				kind:  chatRowActivity,
				parts: []partRef{ref},
			})
		}
	}
	flush()
	insertCompaction()
	for i := 0; i+1 < len(rows); i++ {
		rows[i].gap = gapAfter(rows[i], rows[i+1])
	}
	markCopy(rows)
	return rows
}

// markCopy marks the text its turn ends on, which carries the turn's copy control: a turn that ends on a call shows none, so no control sits between calls.
func markCopy(rows []chatRow) {
	last := -1
	for i := range rows {
		if row := rows[i]; row.kind == chatRowMessage && row.message != nil && row.message.Role == agent.RoleUser {
			if last >= 0 && last == i-1 {
				rows[last].copy = true
			}
			last = -1
		}
		if rowText(rows[i]) != "" {
			last = i
		}
	}
	if last >= 0 && last == len(rows)-1 {
		rows[last].copy = true
	}
}

// rowText is the text a row shows, which a copy control copies, or empty for a row that shows none.
func rowText(row chatRow) string {
	switch row.kind {
	case chatRowText:
		if len(row.parts) > 0 {
			return row.parts[0].part.Text
		}
	case chatRowMessage:
		if row.message != nil && row.message.Role == agent.RoleAssistant {
			return row.message.Text
		}
	}
	return ""
}

// gapAfter is the space below a row: a user's turn stands apart, prose sits a step from activity, and activity runs close. A row that widens its hit area paints into that space, so its text keeps the gap.
func gapAfter(row, next chatRow) float32 {
	user := func(r chatRow) bool {
		return r.kind == chatRowMessage && r.message != nil && r.message.Role == agent.RoleUser
	}
	switch {
	case user(next):
		return chatGapTurn
	case user(row) || row.kind == chatRowCompaction || next.kind == chatRowCompaction:
		return chatGapBlock
	}
	if line(row) != line(next) {
		return chatGapBlock
	}
	return chatGapInline
}

// line reports whether a row is a line of activity rather than the agent's prose.
func line(row chatRow) bool {
	return row.kind == chatRowActivity
}

// activityKey names a run of activity by its first part, so the row stays open as calls append to its end.
func activityKey(conv *agent.Conversation, first partRef) string {
	return fmt.Sprintf("%d:g%d:%d", conv.ID, first.message.ID, first.index)
}

// reasoningVisible reports whether a reasoning part has something to show: text, or a thought still coming. A finished part with no text leaves no empty row.
func reasoningVisible(part agent.Part) bool {
	if part.Type != agent.PartReasoning {
		return false
	}
	return strings.TrimSpace(part.Text) != "" ||
		part.Status == agent.PartRunning ||
		part.Status == agent.PartStreaming
}

// messagePartsVisible reports whether a message has a part worth drawing.
func messagePartsVisible(m *agent.Message) bool {
	for _, part := range m.Parts {
		switch part.Type {
		case agent.PartTool:
			return true
		case agent.PartText:
			if strings.TrimSpace(part.Text) != "" {
				return true
			}
		case agent.PartReasoning:
			if reasoningVisible(part) {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// messageVisible reports whether a message draws anything. A streaming message draws its waiting row; a finished empty one would only leave a gap.
func messageVisible(m *agent.Message) bool {
	if m == nil {
		return false
	}
	if m.Err != "" || strings.TrimSpace(m.Text) != "" {
		return true
	}
	if m.Role == agent.RoleAssistant && !m.Done {
		return true
	}
	if len(m.ToolCalls) > 0 {
		return true
	}
	for _, part := range m.Parts {
		switch part.Type {
		case agent.PartTool:
			return true
		case agent.PartText:
			if strings.TrimSpace(part.Text) != "" {
				return true
			}
		case agent.PartReasoning:
			if reasoningVisible(part) {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// toolGroupCounts counts a group's calls, counting a file read or changed more than once only once.
func toolGroupCounts(tools []partRef) (edits, reads, searches, shells, others int) {
	edited := map[string]bool{}
	read := map[string]bool{}
	for _, tool := range tools {
		part := tool.part
		if part.Type != agent.PartTool {
			continue
		}
		desc := toolpkg.Describe(part.Tool)
		switch desc.Kind {
		case toolpkg.KindRead:
			if path := toolInputValue(part.Input, "path"); path != "" && desc.Path {
				read[filepath.Clean(path)] = true
			} else {
				reads++
			}
		case toolpkg.KindEdit:
			if path := toolInputValue(part.Input, "path"); path != "" && desc.Path {
				edited[filepath.Clean(path)] = true
			} else {
				edits++
			}
		case toolpkg.KindSearch:
			searches++
		case toolpkg.KindShell:
			shells++
		default:
			others++
		}
	}
	edits += len(edited)
	reads += len(read)
	return edits, reads, searches, shells, others
}
