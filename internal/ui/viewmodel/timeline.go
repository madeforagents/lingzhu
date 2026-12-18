// Package viewmodel builds the view models the window draws, without importing the UI.
package viewmodel

import (
	"fmt"
	"path/filepath"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/locales"
	toolpkg "lingzhu/internal/workspace/tool"
)

// Timeline styles: grouped folds a run of calls into one activity row, and separate lists reads and file changes on rows of their own.
const (
	TimelineGrouped  = "grouped"
	TimelineSeparate = "separate"
)

// RowKind says what a row holds: a whole message, one text part, a run of activity, the summary divider, or a model error.
type RowKind uint8

const (
	RowMessage RowKind = iota
	RowText
	RowActivity
	RowCompaction
	RowError
)

// ActivityKind says what a run of activity holds: calls and thoughts folded together, reads alone, or file changes alone.
type ActivityKind uint8

const (
	ActivityContext ActivityKind = iota
	ActivityRead
	ActivityFile
)

// PartRef is one visible part of a conversation, with the message that holds it.
type PartRef struct {
	Message *Message
	Index   int
	Part    *Part
}

// Vertical rhythm of the message list, shared with the chat layout.
const (
	GapInline float32 = 16
	GapBlock  float32 = 24
	GapTurn   float32 = 32
)

// Row is one row of the message list: a message, one text part of a reply, a run of the agent's thoughts and calls, or a summary divider.
type Row struct {
	Key      any
	Kind     RowKind
	Activity ActivityKind
	Gap      float32
	Spacer   float32
	Copy     bool
	Footer   bool
	Message  *Message
	Parts    []PartRef
	// Shape changes when fixed row content or layout changes, so the list remakes the row; streamed text updates in place.
	Shape uint64
}

// Signature hashes the fields a row projection copies, so cached rows follow every displayed change.
func Signature(conv *agent.Conversation, separate bool) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	mix := func(value uint64) {
		h ^= value
		h *= prime64
	}
	mixString := func(value string) {
		for i := 0; i < len(value); i++ {
			mix(uint64(value[i]))
		}
		mix(0)
	}
	mix(conv.ViewRevision())
	if separate {
		mix(9)
	}
	if conv.Busy() {
		mix(6)
	}
	mixString(conv.Summary)
	mix(conv.SummaryCutoff)
	for _, m := range conv.Messages {
		mix(m.ID)
		mix(uint64(m.Role))
		mix(uint64(len(m.Parts)))
		if m.Done {
			mix(4)
		}
		mixString(m.Text)
		mixString(m.Err)
		if m.Meta != nil {
			mix(uint64(m.Meta.Cost * 1e6))
		}
		for i := range m.Parts {
			part := &m.Parts[i]
			mix(uint64(partKind(part.Type)))
			mix(uint64(partStatus(part.Status)))
			mixString(part.Tool)
			mixString(part.Text)
			mixString(part.ToolCallID)
			mixString(part.Input)
			mixString(part.Output)
			mixString(part.Diff)
			mixString(part.Error)
			mixString(part.ErrorKind)
			mixString(part.OutputID)
			mixString(part.Outcome)
			if part.Truncated {
				mix(7)
			}
			mix(uint64(part.StartedAt))
			mix(uint64(part.CompletedAt))
		}
	}
	return h
}

// Rows groups adjacent thoughts and calls into runs, breaking them at text, questions, turns and summaries; separate also splits reads and edits.
func Rows(conv *agent.Conversation, separate bool) []Row {
	messages := conv.Messages
	views := make([]*Message, len(messages))
	for i, message := range messages {
		views[i] = viewMessage(message)
	}
	return buildRows(conv, separate, views)
}

// buildRows projects the given message views into rows, stamping each row with its own fixed content shape.
func buildRows(conv *agent.Conversation, separate bool, views []*Message) []Row {
	messages := conv.Messages
	rows := make([]Row, 0, len(messages)+1)
	inserted := conv.Summary == ""
	var activity []PartRef
	var kind ActivityKind

	flush := func() {
		if len(activity) == 0 {
			return
		}
		parts := activity
		groupKind := kind
		activity = nil
		kind = ActivityContext
		rows = append(rows, Row{
			Key:      ActivityKey(conv.ID, parts[0]),
			Kind:     RowActivity,
			Activity: groupKind,
			Parts:    parts,
			Shape:    activityRowShape(parts),
		})
	}
	insertCompaction := func() {
		if inserted {
			return
		}
		flush()
		rows = append(rows, Row{
			Key:  fmt.Sprintf("%d:compaction:%d", conv.ID, conv.SummaryCutoff),
			Kind: RowCompaction,
		})
		inserted = true
	}

	for i := range len(messages) {
		if !inserted && messages[i].ID > conv.SummaryCutoff {
			insertCompaction()
		}
		message := messages[i]
		view := views[i]
		if !MessageVisible(message) {
			continue
		}
		if message.Role != agent.RoleAssistant || !MessagePartsVisible(message) {
			flush()
			if message.Role != agent.RoleAssistant || strings.TrimSpace(message.Text) != "" {
				rows = append(rows, Row{Key: message.ID, Kind: RowMessage, Message: view, Shape: messageRowShape(view)})
			}
			if message.Role == agent.RoleAssistant && message.Err != "" {
				rows = append(rows, Row{Key: fmt.Sprintf("%d:error:%d", conv.ID, message.ID), Kind: RowError, Message: view, Shape: messageRowShape(view)})
			}
			continue
		}
		for j := range message.Parts {
			part := &message.Parts[j]
			if partJoinsActivity(*part) {
				if part.Type == agent.PartReasoning && !reasoningVisible(*part) {
					continue
				}
				ref := PartRef{Message: view, Index: j, Part: &view.Parts[j]}
				if separate && part.Type == agent.PartTool && part.Status == agent.PartError {
					flush()
					activity = []PartRef{ref}
					flush()
					continue
				}
				next := ActivityContext
				if separate {
					next = partActivity(*part)
				}
				if len(activity) > 0 && next != kind {
					flush()
				}
				if len(activity) == 0 {
					kind = next
				}
				activity = append(activity, ref)
				continue
			}
			if part.Type == agent.PartText {
				if strings.TrimSpace(part.Text) == "" {
					continue
				}
				flush()
				rows = append(rows, Row{
					Key:   fmt.Sprintf("%d:text:%d:%d", conv.ID, message.ID, j),
					Kind:  RowText,
					Parts: []PartRef{{Message: view, Index: j, Part: &view.Parts[j]}},
					Shape: partShape(&view.Parts[j]),
				})
				continue
			}
			flush()
			ref := PartRef{Message: view, Index: j, Part: &view.Parts[j]}
			rows = append(rows, Row{
				Key:   ActivityKey(conv.ID, ref),
				Kind:  RowActivity,
				Parts: []PartRef{ref},
				Shape: activityRowShape([]PartRef{ref}),
			})
		}
		if message.Err != "" {
			flush()
			rows = append(rows, Row{Key: fmt.Sprintf("%d:error:%d", conv.ID, message.ID), Kind: RowError, Message: view, Shape: messageRowShape(view)})
		}
	}
	flush()
	insertCompaction()
	for i := 0; i+1 < len(rows); i++ {
		rows[i].Gap = gapAfter(rows[i], rows[i+1])
	}
	running := conv.Busy()
	settleLast(rows, running)
	markCopy(rows, running)
	return rows
}

// settleLast keeps the last row's prose gap while the turn may still add a call below it, so the call takes that room instead of moving the text.
func settleLast(rows []Row, running bool) {
	n := len(rows)
	if n == 0 {
		return
	}
	if rows[n-1].Kind != RowActivity && (userRow(rows[n-1]) || running) {
		rows[n-1].Gap = GapBlock
	}
}

// userRow reports whether a row is the user's own message.
func userRow(row Row) bool {
	return row.Kind == RowMessage && row.Message != nil && row.Message.Role == RoleUser
}

// ActivityKey names a run of activity by its first part, so the row stays open as calls append to its end.
func ActivityKey(convID uint64, first PartRef) string {
	return fmt.Sprintf("%d:g%d:%d", convID, first.Message.ID, first.Index)
}

// PartKey names one message part's open state.
func PartKey(convID uint64, ref PartRef) string {
	return fmt.Sprintf("%d:%d:%d", convID, ref.Message.ID, ref.Index)
}

// CallKeys finds a tool call and returns its row, group key and part key.
func CallKeys(convID uint64, rows []Row, callID string) (rowIndex int, groupKey, partKey string, ok bool) {
	if callID == "" {
		return 0, "", "", false
	}
	for i, row := range rows {
		if row.Kind != RowActivity || len(row.Parts) == 0 {
			continue
		}
		for _, ref := range row.Parts {
			if ref.Part.Type == PartTool && ref.Part.ToolCallID == callID {
				return i, ActivityKey(convID, row.Parts[0]), PartKey(convID, ref), true
			}
		}
	}
	return 0, "", "", false
}

// ToolGroupCounts counts a group's known files and other calls; a call without a readable path does not claim another file.
func ToolGroupCounts(tools []PartRef) (edits, reads, searches, shells, others int) {
	edited := map[string]bool{}
	read := map[string]bool{}
	for _, tool := range tools {
		part := tool.Part
		if part.Type != PartTool {
			continue
		}
		desc := toolpkg.Describe(part.Tool)
		switch desc.Kind {
		case toolpkg.KindRead:
			if path := InputValue(part.Input, "path"); path != "" && desc.Path {
				read[filepath.Clean(path)] = true
			}
		case toolpkg.KindEdit:
			if path := InputValue(part.Input, "path"); path != "" && desc.Path {
				edited[filepath.Clean(path)] = true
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

// ToolFileNames lists the files a run of calls touched, once each, by name.
func ToolFileNames(tools []PartRef) []string {
	seen := map[string]bool{}
	var names []string
	for _, tool := range tools {
		if tool.Part.Type != PartTool {
			continue
		}
		path := InputValue(tool.Part.Input, "path")
		if path == "" {
			continue
		}
		clean := filepath.Clean(path)
		if seen[clean] {
			continue
		}
		seen[clean] = true
		name := filepath.Base(clean)
		if name == "." || name == string(filepath.Separator) {
			name = clean
		}
		names = append(names, name)
	}
	return names
}

// ReadGroupLabel names the files a run of reads opened, and falls back to a count when there are many.
func ReadGroupLabel(names []string, text locales.Messages) string {
	if len(names) == 0 {
		return text.ToolGroupRead()
	}
	if len(names) > 3 {
		return text.ToolGroupRead() + " " + GroupFiles(len(names), text)
	}
	return text.ToolGroupRead() + " " + strings.Join(names, ", ")
}

// FileGroupLabel names the files a run of changes touched, and falls back to a count when there are many.
func FileGroupLabel(names []string, text locales.Messages) string {
	if len(names) == 0 {
		return text.ToolGroupEdit()
	}
	if len(names) > 3 {
		return text.ToolGroupEdit() + " " + GroupFiles(len(names), text)
	}
	return text.ToolGroupEdit() + " " + strings.Join(names, ", ")
}

// ToolGroupLabel names a group by what it did: "Ran 2 commands · Read 3 files". Changes and commands name it before reads.
func ToolGroupLabel(tools []PartRef, text locales.Messages) string {
	edits, reads, searches, shells, others := ToolGroupCounts(tools)
	var phrases []string
	if edits > 0 {
		phrases = append(phrases, text.ToolGroupEdit()+" "+GroupFiles(edits, text))
	} else if toolGroupHasKind(tools, toolpkg.KindEdit) {
		phrases = append(phrases, text.ToolGroupEdit())
	}
	if shells > 0 {
		phrases = append(phrases, text.ToolGroupShell()+" "+GroupCommands(shells, text))
	}
	if others > 0 {
		phrases = append(phrases, text.ToolGroupUse()+" "+GroupTools(others, text))
	}
	if reads > 0 {
		phrases = append(phrases, text.ToolGroupRead()+" "+GroupFiles(reads, text))
	} else if toolGroupHasKind(tools, toolpkg.KindRead) {
		phrases = append(phrases, text.ToolGroupRead())
	}
	if searches > 0 {
		phrases = append(phrases, text.ToolGroupSearch()+" "+GroupTimes(searches, text))
	}
	if len(phrases) == 0 {
		return text.ToolOther()
	}
	return strings.Join(phrases, " · ")
}

// toolGroupHasKind reports whether a group contains a call of kind, even when its path is not known yet.
func toolGroupHasKind(tools []PartRef, kind toolpkg.Kind) bool {
	for _, tool := range tools {
		if tool.Part.Type == PartTool && toolpkg.Describe(tool.Part.Tool).Kind == kind {
			return true
		}
	}
	return false
}

// GroupFiles, GroupCommands, GroupTimes and GroupTools pick the singular or plural noun of a group label.
func GroupFiles(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupFilesOne(n)
	}
	return text.ToolGroupFilesOther(n)
}

func GroupCommands(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupCommandsOne(n)
	}
	return text.ToolGroupCommandsOther(n)
}

func GroupTimes(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupTimesOne(n)
	}
	return text.ToolGroupTimesOther(n)
}

func GroupTools(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupToolsOne(n)
	}
	return text.ToolGroupToolsOther(n)
}

// Text is the text a row shows, which a copy control copies, or empty for a row that shows none.
func Text(row Row) string {
	switch row.Kind {
	case RowText:
		if len(row.Parts) > 0 {
			return row.Parts[0].Part.Text
		}
	case RowMessage:
		if row.Message != nil && row.Message.Role == RoleAssistant {
			return row.Message.Text
		}
	}
	return ""
}

// ReasoningVisible reports whether a reasoning part has something to show: text, or a thought still coming.
func ReasoningVisible(part Part) bool {
	if part.Type != PartReasoning {
		return false
	}
	return strings.TrimSpace(part.Text) != "" ||
		part.Status == PartRunning ||
		part.Status == PartStreaming
}

// reasoningVisible reports whether a domain reasoning part has something to show.
func reasoningVisible(part agent.Part) bool {
	if part.Type != agent.PartReasoning {
		return false
	}
	return strings.TrimSpace(part.Text) != "" ||
		part.Status == agent.PartRunning ||
		part.Status == agent.PartStreaming
}

// MessagePartsVisible reports whether a message has a part worth drawing.
func MessagePartsVisible(m *agent.Message) bool {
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

// MessageVisible reports whether a message draws anything; an empty one would only leave a gap.
func MessageVisible(m *agent.Message) bool {
	if m == nil {
		return false
	}
	if m.Err != "" || strings.TrimSpace(m.Text) != "" {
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

// markCopy marks the text a turn ends on, which carries the turn's copy control once the turn is done.
func markCopy(rows []Row, running bool) {
	last := -1
	mark := func(end int, settled bool) {
		if last < 0 || !settled {
			return
		}
		for i := last + 1; i < end; i++ {
			if rows[i].Kind != RowError {
				return
			}
		}
		rows[last].Footer = true
		rows[last].Copy = true
	}
	for i := range rows {
		if userRow(rows[i]) {
			mark(i, true)
			last = -1
		}
		if Text(rows[i]) != "" {
			last = i
		}
	}
	mark(len(rows), !running)
}

// gapAfter keeps assistant rows evenly spaced, with a wider boundary before a user's turn.
func gapAfter(_ Row, next Row) float32 {
	if userRow(next) {
		return GapTurn
	}
	return GapBlock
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

// partJoinsActivity reports whether a part folds into the run of activity around it. Text and a question stand on their own rows.
func partJoinsActivity(part agent.Part) bool {
	switch part.Type {
	case agent.PartText:
		return false
	case agent.PartTool:
		return part.Tool != "question" || part.Status == agent.PartError
	}
	return true
}

// partActivity says which row a call belongs on in the separate timeline style.
func partActivity(part agent.Part) ActivityKind {
	if part.Type != agent.PartTool {
		return ActivityContext
	}
	switch part.Tool {
	case "read":
		return ActivityRead
	case "edit", "write", "patch":
		return ActivityFile
	}
	return ActivityContext
}
