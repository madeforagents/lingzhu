// Package viewmodel builds the view models the window draws, without importing the UI.
package viewmodel

import (
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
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

// RowKind says what a row holds: a whole message, one text part, a run of activity, the summary divider, a model error, or a turn tail.
type RowKind uint8

const (
	RowMessage RowKind = iota
	RowText
	RowActivity
	RowCompaction
	RowError
	RowTail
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

// Vertical rhythm of the message list, shared with the chat layout: siblings sit 16 apart, activity 20, user turns and events 32.
const (
	GapInline float32 = 16
	GapBlock  float32 = 20
	GapTurn   float32 = 32
	// GapTail places a live status lane under its prompt without touching the prompt's hover actions.
	GapTail float32 = 22
)

// Tail is a turn's status line or settled footer: its copy source, cost and interrupted mark.
type Tail struct {
	Last        bool
	Copy        bool
	Interrupted bool
	Reserve     bool
	Cost        string
	Message     *Message
	Part        *Part
}

// Row is one row of the message list: a message, one text part of a reply, a run of the agent's thoughts and calls, a summary divider, or a turn tail.
type Row struct {
	Key      any
	Kind     RowKind
	Activity ActivityKind
	Gap      float32
	Spacer   float32
	// Running marks a compaction divider whose summary is still being written.
	Running bool
	Message *Message
	Parts   []PartRef
	Tail    Tail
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
	if conv.Compacting {
		mix(5)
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
			mixString(part.Image)
			mix(uint64(len(part.Images)))
			for _, image := range part.Images {
				mixString(image)
			}
			mix(uint64(len(part.Loaded)))
			for _, path := range part.Loaded {
				mixString(path)
			}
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
	if conv.Compacting {
		rows = append(rows, Row{
			Key:     fmt.Sprintf("%d:compaction:running", conv.ID),
			Kind:    RowCompaction,
			Running: true,
		})
	}
	rows = withTails(conv, rows)
	for i := 0; i+1 < len(rows); i++ {
		if rows[i].Kind == RowTail {
			continue
		}
		rows[i].Gap = gapAfter(rows[i], rows[i+1])
	}
	running := conv.Busy()
	settleLast(rows, running)
	return rows
}

// withTails appends each turn's tail row after its content.
func withTails(conv *agent.Conversation, rows []Row) []Row {
	if len(rows) == 0 {
		if conv.Busy() && !conv.Compacting && len(conv.Messages) > 0 {
			id := conv.Messages[len(conv.Messages)-1].ID
			return []Row{{
				Key:  fmt.Sprintf("%d:tail:%d", conv.ID, id),
				Kind: RowTail,
				Tail: Tail{Last: true},
			}}
		}
		return rows
	}
	var starts []int
	for i, row := range rows {
		if userRow(row) {
			starts = append(starts, i)
		}
	}
	type span struct{ start, end int }
	var spans []span
	if len(starts) == 0 {
		spans = append(spans, span{0, len(rows)})
	} else {
		if starts[0] > 0 {
			spans = append(spans, span{0, starts[0]})
		}
		for k, start := range starts {
			end := len(rows)
			if k+1 < len(starts) {
				end = starts[k+1]
			}
			spans = append(spans, span{start, end})
		}
	}
	out := make([]Row, 0, len(rows)+len(spans))
	for _, sp := range spans {
		out = append(out, rows[sp.start:sp.end]...)
		seg := rows[sp.start:sp.end]
		tail, ok := tailForTurn(conv, seg, sp.end == len(rows))
		if !ok {
			continue
		}
		tail.Key = fmt.Sprintf("%d:tail:%d", conv.ID, turnID(seg))
		out = append(out, tail)
	}
	return out
}

// tailForTurn builds the tail row of one turn, when it has a status, copy control or interruption to show.
func tailForTurn(conv *agent.Conversation, rows []Row, last bool) (Row, bool) {
	if len(rows) == 0 {
		return Row{}, false
	}
	running := conv.Busy()
	lastText := -1
	for i, row := range rows {
		if Text(row) != "" {
			lastText = i
		}
	}
	copyable := lastText >= 0
	for i := lastText + 1; copyable && i < len(rows); i++ {
		if rows[i].Kind != RowError {
			copyable = false
		}
	}
	if last && running {
		copyable = false
	}
	interrupted := false
	for i := range slices.Backward(rows) {
		m := messageOfRow(rows[i])
		if m != nil && m.Role == RoleAssistant {
			interrupted = m.Interrupted
			break
		}
	}
	live := last && running && !conv.Compacting
	hasText := lastText >= 0
	if !copyable && !interrupted && !live && !(last && hasText) {
		return Row{}, false
	}
	tail := Tail{Last: last, Copy: copyable, Interrupted: interrupted}
	if live && proseRow(rows[len(rows)-1]) {
		tail.Reserve = true
	}
	if copyable && lastText >= 0 {
		row := rows[lastText]
		if row.Kind == RowText && len(row.Parts) > 0 {
			tail.Message = row.Parts[0].Message
			tail.Part = row.Parts[0].Part
		} else {
			tail.Message = row.Message
		}
		if tail.Message != nil {
			tail.Cost = tail.Message.CostLabel
		}
	}
	return Row{Kind: RowTail, Tail: tail}, true
}

// turnID names a turn by its first message.
func turnID(rows []Row) uint64 {
	for _, row := range rows {
		if m := messageOfRow(row); m != nil {
			return m.ID
		}
	}
	return 0
}

// messageOfRow returns the message a row draws from.
func messageOfRow(row Row) *Message {
	if row.Message != nil {
		return row.Message
	}
	if len(row.Parts) > 0 {
		return row.Parts[0].Message
	}
	return nil
}

// settleLast keeps the last row's prose gap while the turn may still add a call below it, so the call takes that room instead of moving the text.
func settleLast(rows []Row, running bool) {
	n := len(rows)
	if n == 0 {
		return
	}
	if rows[n-1].Kind == RowTail {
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
	if len(names) > 2 {
		return text.ToolGroupEdit() + " " + GroupFiles(len(names), text)
	}
	return text.ToolGroupEdit() + " " + strings.Join(names, ", ")
}

// ToolGroupLabel names a group by what it did: "Ran 2 commands · Read 3 files".
func ToolGroupLabel(tools []PartRef, text locales.Messages) string {
	return LabelForTools(tools, text).Text
}

// toolFacts gathers what a run of calls did, by OpenCode's activity categories.
type toolFacts struct {
	editPaths   []string
	readPaths   []string
	searches    int
	webSearches int
	pages       int
	skills      int
	shells      int
	used        []string
	hasEdit     bool
	hasRead     bool
}

// collectToolFacts classifies a run's calls without counting a path twice.
func collectToolFacts(tools []PartRef, text locales.Messages) toolFacts {
	var facts toolFacts
	edited := map[string]bool{}
	read := map[string]bool{}
	used := map[string]bool{}
	for _, tool := range tools {
		part := tool.Part
		if part.Type != PartTool {
			continue
		}
		name := part.Tool
		switch name {
		case "read":
			facts.hasRead = true
			if path := InputValue(part.Input, "path"); path != "" {
				clean := filepath.Clean(path)
				if !read[clean] {
					read[clean] = true
					facts.readPaths = append(facts.readPaths, clean)
				}
			}
		case "edit", "write", "patch", "apply_patch", "multiedit":
			facts.hasEdit = true
			path := InputValue(part.Input, "path")
			if path == "" && part.Diff != "" {
				path, _, _ = DiffStats(part.Diff)
			}
			if path != "" {
				clean := filepath.Clean(path)
				if !edited[clean] {
					edited[clean] = true
					facts.editPaths = append(facts.editPaths, clean)
				}
			}
		case "shell", "bash":
			facts.shells++
		case "websearch":
			facts.webSearches++
		case "webfetch":
			facts.pages++
		case "skill":
			facts.skills++
		case "glob", "grep", "list", "search", "tool_search", "opencode_session_search", "opencode_models":
			facts.searches++
		default:
			title := groupToolTitle(name, text)
			if title != "" && !used[title] {
				used[title] = true
				facts.used = append(facts.used, title)
			}
		}
	}
	return facts
}

// groupToolTitle names one used tool in a group label.
func groupToolTitle(name string, text locales.Messages) string {
	if server, tool, ok := toolpkg.MCPServerOf(name); ok {
		if tool != "" {
			return server + "." + tool
		}
		return text.ToolMCP() + " " + server
	}
	return ToolLabel(name, text)
}

// editName returns the file name a group label uses for an edited path.
func editName(path string) string {
	name := filepath.Base(path)
	if name == "." || name == string(filepath.Separator) {
		return path
	}
	return name
}

// editClauses lists up to two edited file names, or counts more.
func editClauses(facts toolFacts, text locales.Messages) []LabelClause {
	if len(facts.editPaths) > 2 {
		return []LabelClause{countClause("edit", len(facts.editPaths), GroupNounFiles(len(facts.editPaths), text))}
	}
	clauses := make([]LabelClause, len(facts.editPaths))
	for i, path := range facts.editPaths {
		clauses[i] = LabelClause{ID: "edit-file-" + path, Text: editName(path)}
	}
	return clauses
}

// exploreClauses lists reads, searches, web searches, pages and skills in OpenCode's order.
func exploreClauses(facts toolFacts, text locales.Messages) []LabelClause {
	var clauses []LabelClause
	if n := len(facts.readPaths); n > 0 {
		clauses = append(clauses, countClause("read", n, GroupNounFiles(n, text)))
	}
	if n := facts.searches; n > 0 {
		clauses = append(clauses, countClause("search", n, GroupNounTimes(n, text)))
	}
	if n := facts.webSearches; n > 0 {
		clauses = append(clauses, countClause("web-search", n, GroupNounWebSearches(n, text)))
	}
	if n := facts.pages; n > 0 {
		clauses = append(clauses, countClause("page", n, GroupNounPages(n, text)))
	}
	if n := facts.skills; n > 0 {
		clauses = append(clauses, countClause("skill", n, GroupNounSkills(n, text)))
	}
	return clauses
}

// usedClauses names each tool used by the group.
func usedClauses(facts toolFacts) []LabelClause {
	clauses := make([]LabelClause, len(facts.used))
	for i, name := range facts.used {
		clauses[i] = LabelClause{ID: "tool-" + name, Text: name}
	}
	return clauses
}

// LabelForTools models a run of tool calls as self-verbed cars, matching OpenCode's activity order.
func LabelForTools(tools []PartRef, text locales.Messages) LabelModel {
	facts := collectToolFacts(tools, text)
	var cars []LabelCar
	if len(facts.editPaths) > 0 || facts.hasEdit {
		cars = append(cars, LabelCar{ID: "edit", Verb: text.ToolGroupEdit(), Clauses: editClauses(facts, text)})
	}
	if facts.shells > 0 {
		cars = append(cars, LabelCar{ID: "shell", Verb: text.ToolGroupShell(), Clauses: []LabelClause{countClause("shell", facts.shells, GroupNounCommands(facts.shells, text))}})
	}
	if len(facts.used) > 0 {
		cars = append(cars, LabelCar{ID: "other", Verb: text.ToolGroupUse(), Clauses: usedClauses(facts)})
	}
	explore := exploreClauses(facts, text)
	if len(explore) > 0 || facts.hasRead {
		verb := text.ToolGroupExplore()
		if len(facts.readPaths) > 0 || facts.hasRead && len(explore) == 0 {
			verb = text.ToolGroupRead()
		}
		cars = append(cars, LabelCar{ID: "explore", Verb: verb, Clauses: explore})
	}
	return LabelModel{Cars: cars, Text: labelText(cars, text)}
}

// labelText writes a car list as one line of text.
func labelText(cars []LabelCar, text locales.Messages) string {
	var phrases []string
	for _, car := range cars {
		phrase := car.Verb
		if len(car.Clauses) > 0 {
			parts := make([]string, len(car.Clauses))
			for i, clause := range car.Clauses {
				if clause.Count > 0 {
					parts[i] = strconv.Itoa(clause.Count) + " " + clause.Noun
				} else {
					parts[i] = clause.Text
				}
			}
			if phrase != "" {
				phrase += " "
			}
			phrase += strings.Join(parts, ", ")
		}
		if phrase != "" {
			phrases = append(phrases, phrase)
		}
	}
	if len(phrases) == 0 {
		return text.ToolOther()
	}
	return strings.Join(phrases, " · ")
}

// countClause names one count of the car, with the noun it rolls beside it.
func countClause(id string, count int, noun string) LabelClause {
	return LabelClause{ID: id, Count: count, Noun: noun}
}

// LabelForReads models a run of reads by their files, falling back to a count.
func LabelForReads(names []string, text locales.Messages) LabelModel {
	car := LabelCar{ID: "read", Verb: text.ToolGroupRead()}
	if len(names) > 3 {
		car.Clauses = []LabelClause{countClause("files", len(names), GroupNounFiles(len(names), text))}
	} else {
		car.Clauses = nameClauses(names)
	}
	return LabelModel{Cars: []LabelCar{car}, Text: ReadGroupLabel(names, text)}
}

// LabelForFiles models a run of file changes by their files, falling back to a count.
func LabelForFiles(names []string, text locales.Messages) LabelModel {
	car := LabelCar{ID: "file", Verb: text.ToolGroupEdit()}
	if len(names) > 2 {
		car.Clauses = []LabelClause{countClause("files", len(names), GroupNounFiles(len(names), text))}
	} else {
		car.Clauses = nameClauses(names)
	}
	return LabelModel{Cars: []LabelCar{car}, Text: FileGroupLabel(names, text)}
}

// nameClauses names the files of a run in the punctuation the full label uses.
func nameClauses(names []string) []LabelClause {
	clauses := make([]LabelClause, len(names))
	for i, name := range names {
		clauses[i] = LabelClause{ID: fmt.Sprintf("name-%d", i), Text: name}
	}
	return clauses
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

// GroupNounFiles picks the file noun alone, for the count to roll beside it.
func GroupNounFiles(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupFilesNounOne()
	}
	return text.ToolGroupFilesNounOther()
}

// GroupNounCommands picks the command noun alone.
func GroupNounCommands(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupCommandsNounOne()
	}
	return text.ToolGroupCommandsNounOther()
}

// GroupNounTimes picks the search noun alone.
func GroupNounTimes(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupTimesNounOne()
	}
	return text.ToolGroupTimesNounOther()
}

// GroupNounTools picks the other-tool noun alone.
func GroupNounTools(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupToolsNounOne()
	}
	return text.ToolGroupToolsNounOther()
}

// GroupWebSearches, GroupPages and GroupSkills pick the singular or plural phrase of a group label.
func GroupWebSearches(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupWebSearchesOne(n)
	}
	return text.ToolGroupWebSearchesOther(n)
}

func GroupPages(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupPagesOne(n)
	}
	return text.ToolGroupPagesOther(n)
}

func GroupSkills(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupSkillsOne(n)
	}
	return text.ToolGroupSkillsOther(n)
}

// GroupNounWebSearches, GroupNounPages and GroupNounSkills pick those nouns alone.
func GroupNounWebSearches(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupWebSearchesNounOne()
	}
	return text.ToolGroupWebSearchesNounOther()
}

func GroupNounPages(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupPagesNounOne()
	}
	return text.ToolGroupPagesNounOther()
}

func GroupNounSkills(n int, text locales.Messages) string {
	if n == 1 {
		return text.ToolGroupSkillsNounOne()
	}
	return text.ToolGroupSkillsNounOther()
}

// LabelClause is one count or name a label car carries.
type LabelClause struct {
	ID    string
	Count int
	Noun  string
	Text  string
}

// LabelCar is one self-verbed train car of an activity label.
type LabelCar struct {
	ID      string
	Verb    string
	Clauses []LabelClause
}

// LabelModel is an activity label broken into cars, with the whole line alongside.
type LabelModel struct {
	Cars []LabelCar
	Text string
	// More counts clauses hidden by a narrow row behind the +N tail.
	More int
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

// gapAfter keeps siblings close, gives activity room, and sets user turns and session events apart.
func gapAfter(above, next Row) float32 {
	if next.Kind == RowTail {
		if userRow(above) {
			return GapTail
		}
		return 0
	}
	if userRow(above) || userRow(next) || eventRow(above) || eventRow(next) {
		return GapTurn
	}
	if proseRow(above) == proseRow(next) {
		return GapInline
	}
	return GapBlock
}

// proseRow reports whether a row holds the assistant's words; user prompts and events space separately.
func proseRow(row Row) bool {
	if row.Kind == RowText {
		return true
	}
	return row.Kind == RowMessage && row.Message != nil && row.Message.Role == RoleAssistant
}

// eventRow reports whether a row marks a session event rather than a reply.
func eventRow(row Row) bool {
	return row.Kind == RowCompaction || row.Kind == RowMessage && row.Message != nil && row.Message.Role == RoleNotice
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
