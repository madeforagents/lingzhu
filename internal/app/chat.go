package app

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/components"
	"lingzhu/internal/permission"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// chat draws the chosen conversation: its title, its messages, and the
// composer that sends the next one. With no conversation open, as after
// deleting the last draft, it offers a new one.
func (a *App) chat(c *ui.Context) {
	conv := a.current()
	if conv == nil {
		a.emptyChat(c)
		return
	}
	t := c.Theme()
	draft := conv.Temporary && len(conv.Messages) == 0
	ui.Column(c.Key(conv.ID)).Grow(1).FillHeight().Children(func() {
		ui.Row(c).
			Height(48).
			PaddingX(20).
			AlignItems(ui.Center).
			Gap(10).
			Children(func() {
				ui.Text(c, a.chatTitle(conv)).
					FontSize(13).
					FontWeight(530).
					MaxLines(1).
					Grow(1)
				if !draft {
					a.workspaceButton(c, conv)
					ui.Text(c, a.modelLabel(conv)).
						FontSize(11).
						TextColor(t.TextMuted)
				}
			})
		// A draft is not a session yet: the welcome, the workspace choice
		// and the composer wait together in the middle of the window, as
		// opencode's new session does, until the first message sends them
		// to the usual places.
		if draft {
			ui.Column(c).Grow(1).Center().Children(func() {
				ui.Column(c).MaxWidth(840).FillWidth().Gap(16).Children(func() {
					a.welcome(c, conv)
					a.draftWorkspace(c, conv)
					a.composer(c, conv)
				})
			})
			return
		}
		list := a.view.listFor(conv.ID)
		rows := chatRows(conv)
		list.Key = func(i int) any { return rows[i].key }
		list.FollowEnd = true
		list.FollowAnimation = &ui.Smooth
		if len(rows) == 0 {
			ui.Column(c).Grow(1).Center().Children(func() {
				a.welcome(c, conv)
			})
		} else {
			ui.List(c, list, len(rows), func(i int) {
				row := rows[i]
				if row.message != nil {
					a.message(c, conv, row.message)
					return
				}
				a.messageActivity(c, conv, row.parts)
			}).
				Grow(1).
				Padding(18, 24).
				Gap(26).
				Justify(ui.End)
		}
		a.composer(c, conv)
	})
}

// partRef is one visible part of a conversation, with the message that
// holds it.
type partRef struct {
	message *agent.Message
	index   int
	part    *agent.Part
}

// chatRow is one row of the message list: a message, or a run of activity
// messages folded into one group.
type chatRow struct {
	key     any
	message *agent.Message
	parts   []partRef
}

// chatRows projects messages into the rows the list draws. Opencode creates
// one assistant message per model step, so a turn often holds several
// messages with one tool call each; they read as one activity until text,
// an error or a new turn breaks the run.
func chatRows(conv *agent.Conversation) []chatRow {
	messages := conv.Messages
	rows := make([]chatRow, 0, len(messages))
	for i := 0; i < len(messages); {
		message := messages[i]
		if !messageActivityOnly(message) {
			rows = append(rows, chatRow{key: message.ID, message: message})
			i++
			continue
		}
		parts := make([]partRef, 0, 4)
		tools := 0
		j := i
		for j < len(messages) && messageActivityOnly(messages[j]) {
			for k := range messages[j].Parts {
				switch messages[j].Parts[k].Type {
				case agent.PartTool:
					tools++
					parts = append(parts, partRef{
						message: messages[j],
						index:   k,
						part:    &messages[j].Parts[k],
					})
				case agent.PartReasoning:
					parts = append(parts, partRef{
						message: messages[j],
						index:   k,
						part:    &messages[j].Parts[k],
					})
				}
			}
			j++
		}
		// The key stays as a second call turns a single row into a group.
		if tools > 1 {
			rows = append(rows, chatRow{key: fmt.Sprintf("parts:%d", message.ID), parts: parts})
		} else {
			for k := i; k < j; k++ {
				rows = append(rows, chatRow{key: fmt.Sprintf("parts:%d", messages[k].ID), message: messages[k]})
			}
		}
		i = j
	}
	return rows
}

// messageActivityOnly reports whether a message holds only reasoning and
// tool calls, with no text or session error, so it can fold into an
// activity group.
func messageActivityOnly(m *agent.Message) bool {
	if m == nil || m.Role != agent.RoleAssistant || m.Err != "" || m.Text != "" {
		return false
	}
	parts := 0
	for _, part := range m.Parts {
		switch part.Type {
		case agent.PartTool, agent.PartReasoning:
			parts++
		case agent.PartText:
			if part.Text != "" {
				return false
			}
		default:
			return false
		}
	}
	return parts > 0
}

// messageActivity draws a run of activity messages as one group in the
// place of an assistant message.
func (a *App) messageActivity(c *ui.Context, conv *agent.Conversation, parts []partRef) {
	ui.Column(c).FillWidth().MaxWidth(760).AlignSelf(ui.Center).Shrink(0).Children(func() {
		a.toolGroup(c, conv, parts)
	})
}

// emptyChat fills the window when no conversation is open.
func (a *App) emptyChat(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Grow(1).FillHeight().Center().Children(func() {
		ui.Column(c).MaxWidth(420).Gap(10).Children(func() {
			ui.Text(c, a.text.WelcomeTitle()).
				FontSize(22).
				FontWeight(600).
				TextAlign(ui.Center)
			ui.Text(c, a.text.NoChats()).
				TextColor(t.TextMuted).
				TextAlign(ui.Center)
			ui.Row(c).Justify(ui.Center).Children(func() {
				components.ContrastButton(c, a.text.NewChat(), func() {
					a.newChat()
				})
			})
		})
	})
}

// welcome fills an empty conversation.
func (a *App) welcome(c *ui.Context, conv *agent.Conversation) {
	t := c.Theme()
	subtitle := a.text.WelcomeDemo()
	if a.hasModel(conv) {
		subtitle = a.text.WelcomeModel(a.modelLabel(conv))
	}
	ui.Column(c).MaxWidth(400).AlignSelf(ui.Center).Gap(8).Children(func() {
		ui.Text(c, a.text.WelcomeTitle()).
			FontSize(22).
			FontWeight(600).
			TextAlign(ui.Center)
		ui.Text(c, subtitle).
			TextColor(t.TextMuted).
			LineHeight(1.5).
			TextAlign(ui.Center)
	})
}

// message builds one turn: the user's in a quiet bubble on the right, the
// assistant's as Markdown, streaming while it comes.
func (a *App) message(c *ui.Context, conv *agent.Conversation, m *agent.Message) {
	t := c.Theme()
	if m.Role == agent.RoleUser {
		ui.Column(c).FillWidth().MaxWidth(760).AlignSelf(ui.Center).Children(func() {
			ui.Row(c).FillWidth().Children(func() {
				ui.Spacer(c)
				ui.Text(c, m.Text).
					Selectable().
					Padding(8, 12).
					Radius(10).
					Background(t.Surface).
					MaxWidth(560).
					MaxWidthPercent(82)
			})
		})
		return
	}
	ui.Column(c).FillWidth().MaxWidth(760).AlignSelf(ui.Center).Gap(6).Children(func() {
		if m.Role == agent.RoleAssistant && len(m.Parts) > 0 {
			a.messageParts(c, conv, m)
		} else {
			if m.Text == "" && !m.Done {
				a.waitingRow(c, conv, m)
			}
			if m.Done {
				markdown.View(c, m.Text, &a.view.md)
			} else {
				markdown.Stream(c, m.Text, &a.view.md)
			}
		}
		if m.Err != "" {
			text := m.Err
			if text == agent.ErrToolLimit {
				text = a.text.ToolLimit()
			}
			ui.Text(c, text).
				FontSize(12).
				TextColor(t.Danger).
				Selectable()
		}
	})
}

// messageParts draws an assistant turn's text and tool calls in order.
func (a *App) messageParts(c *ui.Context, conv *agent.Conversation, m *agent.Message) {
	for i := 0; i < len(m.Parts); {
		part := &m.Parts[i]
		switch part.Type {
		case agent.PartText:
			if part.Text == "" {
				i++
				continue
			}
			if part.Status == agent.PartStreaming {
				markdown.Stream(c, part.Text, &a.view.md)
			} else {
				markdown.View(c, part.Text, &a.view.md)
			}
			i++
		case agent.PartReasoning:
			a.reasoningRow(c, conv, m, part, i)
			i++
		case agent.PartTool:
			// A run of calls between text reads as one activity, as
			// opencode's timeline does. Empty text parts do not split it,
			// since they draw nothing.
			refs := make([]partRef, 0, 4)
			j := i
			for j < len(m.Parts) {
				next := &m.Parts[j]
				if next.Type == agent.PartTool {
					refs = append(refs, partRef{message: m, index: j, part: next})
					j++
					continue
				}
				if next.Type == agent.PartText && next.Text == "" {
					j++
					continue
				}
				break
			}
			if len(refs) > 1 {
				a.toolGroup(c, conv, refs)
			} else if len(refs) == 1 {
				a.toolRow(c, conv, refs[0].message, refs[0].part, refs[0].index)
			}
			i = j
		default:
			i++
		}
	}
}

// waitingRow says the next model step has not produced anything yet, and
// how long it has waited.
func (a *App) waitingRow(c *ui.Context, conv *agent.Conversation, m *agent.Message) {
	t := c.Theme()
	seconds := a.waitedSeconds(c, conv, m)
	ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, a.text.WaitingModel()).FontSize(12).TextColor(t.TextMuted)
		if seconds > 0 {
			ui.Text(c, a.text.ElapsedSeconds(seconds)).FontSize(11).TextColor(t.TextMuted)
		}
	})
	c.After(time.Second)
}

// waitedSeconds returns how long a streaming message has waited, starting
// its clock the first time it shows.
func (a *App) waitedSeconds(c *ui.Context, conv *agent.Conversation, m *agent.Message) int {
	key := fmt.Sprintf("%d:%d", conv.ID, m.ID)
	start := a.view.waitStart(key, c.Now())
	seconds := int(c.Now().Sub(start).Seconds())
	if seconds < 0 {
		return 0
	}
	return seconds
}

// reasoningRow draws a step's thinking as a row, open to its text.
func (a *App) reasoningRow(c *ui.Context, conv *agent.Conversation, m *agent.Message, part *agent.Part, index int) {
	t := c.Theme()
	key := fmt.Sprintf("%d:%d:r%d", conv.ID, m.ID, index)
	open := a.view.openPart(key)
	thinking := part.Status == agent.PartRunning || part.Status == agent.PartStreaming
	label := a.text.ReasoningDone()
	if thinking {
		label = a.text.ReasoningThinking()
	}

	ui.Column(c).Key(key).FillWidth().Shrink(0).Gap(0).Children(func() {
		disclosure := ui.CollapsibleBase(c, open)
		row := disclosure.Trigger.
			FillWidth().
			MinHeight(28).
			Padding(0, 6).
			Radius(6).
			AlignItems(ui.Center).
			Gap(8).
			Cursor(ui.CursorPointer)
		if row.Hovered() {
			row.Background(t.SurfaceHover)
		}
		row.Label(label)
		row.Children(func() {
			ui.Text(c, label).FontSize(12).FontWeight(440).TextColor(t.TextMuted).MaxLines(1).Grow(1)
			if thinking {
				if seconds := a.waitedSeconds(c, conv, m); seconds > 0 {
					ui.Text(c, a.text.ElapsedSeconds(seconds)).FontSize(11).TextColor(t.TextMuted).Shrink(0)
				}
				c.After(time.Second)
			}
			toolArrow(c, *open)
		})
		disclosure.Panel(func() { a.reasoningDetails(c, part) }).FillWidth()
	})
}

// reasoningDetails shows a step's thinking.
func (a *App) reasoningDetails(c *ui.Context, part *agent.Part) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(2, 0, 6, 0).Children(func() {
		ui.Column(c).FillWidth().
			Margin(0, 0, 0, 6).
			Padding(0, 0, 0, 10).
			BorderWidth(0, 0, 0, 1).
			BorderColor(t.Border).
			Children(func() {
				ui.Column(c).FillWidth().Background(t.Surface).Radius(6).Padding(6, 8).Children(func() {
					ui.Scroll(c).MaxHeight(320).Children(func() {
						ui.Text(c, part.Text).FontSize(12).TextColor(t.TextMuted).Selectable()
					})
				})
			})
	})
}

// toolRow draws one tool call as a line of activity, opening to its output,
// diff or error, as opencode's timeline does.
func (a *App) toolRow(c *ui.Context, conv *agent.Conversation, m *agent.Message, part *agent.Part, index int) {
	t := c.Theme()
	key := fmt.Sprintf("%d:%d:%d", conv.ID, m.ID, index)
	label := a.toolLabel(part.Tool)
	summary := toolSummary(part.Tool, part.Input)
	name := label
	if summary != "" {
		name += " " + summary
	}
	detail := part.Output != "" || part.Diff != "" || part.Error != ""
	open := a.view.openPart(key)

	ui.Column(c).Key(key).FillWidth().Shrink(0).Gap(0).Children(func() {
		if !detail {
			ui.Row(c).FillWidth().MinHeight(28).Padding(0, 6).AlignItems(ui.Center).Gap(8).
				Children(func() { a.toolRowText(c, part, label, summary, false, false) })
			return
		}
		disclosure := ui.CollapsibleBase(c, open)
		row := disclosure.Trigger.
			FillWidth().
			MinHeight(28).
			Padding(0, 6).
			Radius(6).
			AlignItems(ui.Center).
			Gap(8).
			Cursor(ui.CursorPointer)
		if row.Hovered() {
			row.Background(t.SurfaceHover)
		}
		row.Label(name)
		row.Children(func() { a.toolRowText(c, part, label, summary, true, *open) })
		disclosure.Panel(func() { a.toolDetails(c, part, summary) }).FillWidth()
	})
}

// toolGroup draws a run of tool calls as one line of activity, opening to
// the calls themselves. It keeps a turn that reads, searches and runs a few
// commands short.
func (a *App) toolGroup(c *ui.Context, conv *agent.Conversation, tools []partRef) {
	if len(tools) < 2 {
		if len(tools) == 1 {
			tool := tools[0]
			a.toolRow(c, conv, tool.message, tool.part, tool.index)
		}
		return
	}
	t := c.Theme()
	first := tools[0]
	key := fmt.Sprintf("%d:g%d:%d", conv.ID, first.message.ID, first.index)
	label := a.toolGroupLabel(tools)
	open := a.view.openPart(key)

	ui.Column(c).Key(key).FillWidth().Shrink(0).Gap(0).Children(func() {
		disclosure := ui.CollapsibleBase(c, open)
		row := disclosure.Trigger.
			FillWidth().
			MinHeight(28).
			Padding(0, 6).
			Radius(6).
			AlignItems(ui.Center).
			Gap(8).
			Cursor(ui.CursorPointer)
		if row.Hovered() {
			row.Background(t.SurfaceHover)
		}
		row.Label(label)
		row.Children(func() {
			ui.Text(c, label).FontSize(12).FontWeight(440).TextColor(t.Text).MaxLines(1).Grow(1)
			a.toolGroupStatus(c, conv, tools, *open)
			toolArrow(c, *open)
		})
		disclosure.Panel(func() { a.toolGroupDetails(c, conv, tools) }).FillWidth()
	})
}

// toolGroupDetails lists a group's calls and thoughts, each a row of its
// own.
func (a *App) toolGroupDetails(c *ui.Context, conv *agent.Conversation, tools []partRef) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(2, 0, 6, 0).Children(func() {
		ui.Column(c).FillWidth().
			Margin(0, 0, 0, 6).
			Padding(0, 0, 0, 10).
			BorderWidth(0, 0, 0, 1).
			BorderColor(t.Border).
			Gap(2).
			Children(func() {
				for _, tool := range tools {
					if tool.part.Type == agent.PartReasoning {
						a.reasoningRow(c, conv, tool.message, tool.part, tool.index)
						continue
					}
					a.toolRow(c, conv, tool.message, tool.part, tool.index)
				}
			})
	})
}

// toolGroupStatus says whether a group is still working, failed, or was
// stopped or denied, or is waiting on a thought.
func (a *App) toolGroupStatus(c *ui.Context, conv *agent.Conversation, tools []partRef, open bool) {
	t := c.Theme()
	running, failed, canceled, denied, thinking := false, false, false, false, false
	var thought *agent.Message
	for _, tool := range tools {
		part := tool.part
		if part.Type == agent.PartReasoning {
			if part.Status == agent.PartRunning || part.Status == agent.PartStreaming {
				thinking = true
				if thought == nil {
					thought = tool.message
				}
			}
			continue
		}
		switch part.Status {
		case agent.PartRunning, agent.PartStreaming:
			running = true
		case agent.PartError:
			switch part.Error {
			case context.Canceled.Error():
				canceled = true
			case permission.ErrDenied.Error():
				denied = true
			default:
				failed = true
			}
		}
	}
	if running {
		ui.Text(c, a.text.ToolRunning()).FontSize(11).TextColor(t.TextMuted).Shrink(0)
		return
	}
	if failed {
		ui.Text(c, a.text.ToolFailed()).FontSize(11).TextColor(t.Danger).Shrink(0)
		return
	}
	if canceled {
		ui.Text(c, a.text.ToolCanceled()).FontSize(11).TextColor(t.TextMuted).Shrink(0)
		return
	}
	if denied {
		ui.Text(c, a.text.ToolDenied()).FontSize(11).TextColor(t.TextMuted).Shrink(0)
		return
	}
	if thinking && !open {
		ui.Text(c, a.text.ReasoningThinking()).FontSize(11).TextColor(t.TextMuted).Shrink(0)
		if thought != nil {
			if seconds := a.waitedSeconds(c, conv, thought); seconds > 0 {
				ui.Text(c, a.text.ElapsedSeconds(seconds)).FontSize(11).TextColor(t.TextMuted).Shrink(0)
			}
		}
		c.After(time.Second)
	}
}

// toolGroupLabel names a group by what it did: "Ran 2 commands · Read 3
// files". Changes and commands name it before reads.
func (a *App) toolGroupLabel(tools []partRef) string {
	edits, reads, searches, shells, others := toolGroupCounts(tools)
	var phrases []string
	if edits > 0 {
		phrases = append(phrases, a.text.ToolGroupEdit()+" "+a.groupFiles(edits))
	}
	if shells > 0 {
		phrases = append(phrases, a.text.ToolGroupShell()+" "+a.groupCommands(shells))
	}
	if others > 0 {
		phrases = append(phrases, a.text.ToolGroupUse()+" "+a.groupTools(others))
	}
	if reads > 0 {
		phrases = append(phrases, a.text.ToolGroupRead()+" "+a.groupFiles(reads))
	}
	if searches > 0 {
		phrases = append(phrases, a.text.ToolGroupSearch()+" "+a.groupTimes(searches))
	}
	if len(phrases) == 0 {
		return a.text.ToolOther()
	}
	return strings.Join(phrases, " · ")
}

// toolGroupCounts counts a group's calls, counting a file read or changed
// more than once only once.
func toolGroupCounts(tools []partRef) (edits, reads, searches, shells, others int) {
	edited := map[string]bool{}
	read := map[string]bool{}
	for _, tool := range tools {
		part := tool.part
		if part.Type != agent.PartTool {
			continue
		}
		switch part.Tool {
		case "read":
			if path := toolInputValue(part.Input, "path"); path != "" {
				read[filepath.Clean(path)] = true
			} else {
				reads++
			}
		case "edit", "write":
			if path := toolInputValue(part.Input, "path"); path != "" {
				edited[filepath.Clean(path)] = true
			} else {
				edits++
			}
		case "glob", "grep":
			searches++
		case "shell":
			shells++
		default:
			others++
		}
	}
	edits += len(edited)
	reads += len(read)
	return edits, reads, searches, shells, others
}

// groupFiles, groupCommands, groupTimes and groupTools pick the singular or
// plural noun of a group label.
func (a *App) groupFiles(n int) string {
	if n == 1 {
		return a.text.ToolGroupFilesOne(n)
	}
	return a.text.ToolGroupFilesOther(n)
}

func (a *App) groupCommands(n int) string {
	if n == 1 {
		return a.text.ToolGroupCommandsOne(n)
	}
	return a.text.ToolGroupCommandsOther(n)
}

func (a *App) groupTimes(n int) string {
	if n == 1 {
		return a.text.ToolGroupTimesOne(n)
	}
	return a.text.ToolGroupTimesOther(n)
}

func (a *App) groupTools(n int) string {
	if n == 1 {
		return a.text.ToolGroupToolsOne(n)
	}
	return a.text.ToolGroupToolsOther(n)
}

// toolRowText is the line a tool call shows: its name, what it touched, how
// it ended, and the arrow that opens it.
func (a *App) toolRowText(c *ui.Context, part *agent.Part, label, summary string, expandable, open bool) {
	t := c.Theme()
	ui.Text(c, label).FontSize(12).FontWeight(530).TextColor(t.TextMuted).MaxLines(1).Shrink(0)
	if summary == "" {
		ui.Spacer(c)
	} else {
		text := ui.Text(c, summary).FontSize(12).TextColor(t.Text).MaxLines(1).Grow(1)
		if part.Tool == "shell" {
			text.Font("monospace").FontSize(11)
		}
	}
	a.toolRowStatus(c, part, open)
	if expandable {
		toolArrow(c, open)
	}
}

// toolArrow draws the chevron that opens a tool row.
func toolArrow(c *ui.Context, open bool) {
	t := c.Theme()
	ui.Box(c).Size(10, 10).Shrink(0).Draw(func(p *ui.Painter, r ui.Rect) {
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		var path ui.Path
		if open {
			path.MoveTo(cx-3, cy-1.5).LineTo(cx, cy+1.5).LineTo(cx+3, cy-1.5)
		} else {
			path.MoveTo(cx-1.5, cy-3).LineTo(cx+1.5, cy).LineTo(cx-1.5, cy+3)
		}
		p.StrokePath(&path, 1.3, t.TextMuted)
	})
}

// toolRowStatus says how a call ended, or counts a diff while it is closed.
func (a *App) toolRowStatus(c *ui.Context, part *agent.Part, open bool) {
	t := c.Theme()
	switch part.Status {
	case agent.PartRunning, agent.PartStreaming:
		ui.Text(c, a.text.ToolRunning()).FontSize(11).TextColor(t.TextMuted).Shrink(0)
		return
	case agent.PartError:
		label := a.text.ToolFailed()
		color := t.Danger
		switch part.Error {
		case context.Canceled.Error():
			label, color = a.text.ToolCanceled(), t.TextMuted
		case permission.ErrDenied.Error():
			label, color = a.text.ToolDenied(), t.TextMuted
		}
		ui.Text(c, label).FontSize(11).TextColor(color).Shrink(0)
		return
	}
	if part.Tool == "shell" && part.Status == agent.PartDone {
		if strings.Contains(part.Output, "(command timed out after ") {
			ui.Text(c, a.text.ToolTimeout()).FontSize(10).TextColor(t.Danger).Shrink(0)
			return
		}
		if code, ok := shellExit(part.Output); ok && code != 0 {
			ui.Text(c, a.text.ToolExit(code)).FontSize(10).TextColor(t.Danger).Shrink(0)
			return
		}
	}
	if part.Diff == "" || open {
		return
	}
	_, additions, deletions := diffStats(part.Diff)
	if additions > 0 {
		ui.Text(c, "+"+strconv.Itoa(additions)).FontSize(10).TextColor(t.Success).Shrink(0)
	}
	if deletions > 0 {
		ui.Text(c, "−"+strconv.Itoa(deletions)).FontSize(10).TextColor(t.Danger).Shrink(0)
	}
}

// toolDetails hangs a call's output, diff or error under its row, along a
// quiet rail.
func (a *App) toolDetails(c *ui.Context, part *agent.Part, summary string) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(2, 0, 6, 0).Children(func() {
		ui.Column(c).FillWidth().
			Margin(0, 0, 0, 6).
			Padding(0, 0, 0, 10).
			BorderWidth(0, 0, 0, 1).
			BorderColor(t.Border).
			Gap(6).
			Children(func() {
				switch {
				case part.Diff != "":
					a.toolDiff(c, part, summary)
				case part.Error != "":
					a.toolError(c, part)
				case part.Output != "":
					a.toolOutput(c, part)
				}
			})
	})
}

// toolDiff shows a file's change: its path and line counts, then the diff.
func (a *App) toolDiff(c *ui.Context, part *agent.Part, summary string) {
	t := c.Theme()
	path, additions, deletions := diffStats(part.Diff)
	if path == "" {
		path = summary
	}
	directory := strings.ReplaceAll(filepath.Dir(path), "\\", "/")
	ui.Column(c).FillWidth().Background(t.Surface).Radius(6).Padding(6, 8).Gap(6).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(0).Shrink(1).Children(func() {
				if directory != "" && directory != "." {
					ui.Text(c, directory+"/").FontSize(10).TextColor(t.TextMuted).MaxLines(1)
				}
				ui.Text(c, filepath.Base(path)).FontSize(11).FontWeight(530).MaxLines(1)
			})
			ui.Spacer(c)
			ui.Row(c).Gap(4).Shrink(0).Children(func() {
				if additions > 0 {
					ui.Text(c, "+"+strconv.Itoa(additions)).FontSize(10).TextColor(t.Success)
				}
				if deletions > 0 {
					ui.Text(c, "−"+strconv.Itoa(deletions)).FontSize(10).TextColor(t.Danger)
				}
			})
		})
		ui.Scroll(c).MaxHeight(320).Children(func() {
			ui.Column(c).Gap(1).Children(func() {
				for _, line := range diffLines(part.Diff) {
					color := t.TextMuted
					switch {
					case strings.HasPrefix(line, "@@"):
					case strings.HasPrefix(line, "+"):
						color = t.Success
					case strings.HasPrefix(line, "-"):
						color = t.Danger
					}
					ui.Text(c, line).Font("monospace").FontSize(11).TextColor(color).MaxLines(1).Selectable()
				}
			})
		})
	})
}

// toolOutput shows a call's output, a shell's command above it, scrolling
// inside a bounded box rather than cutting it off.
func (a *App) toolOutput(c *ui.Context, part *agent.Part) {
	t := c.Theme()
	ui.Column(c).FillWidth().Background(t.Surface).Radius(6).Padding(6, 8).Gap(6).Children(func() {
		if command := toolInputValue(part.Input, "command"); command != "" {
			command = strings.ReplaceAll(command, "\r\n", "\n")
			ui.Text(c, command).Font("monospace").FontSize(11).MaxLines(8).Selectable()
			ui.Box(c).FillWidth().Height(1).Background(t.Border)
		}
		ui.Scroll(c).MaxHeight(240).Children(func() {
			ui.Text(c, part.Output).Font("monospace").FontSize(11).TextColor(t.TextMuted).Selectable()
		})
	})
}

// toolError shows what a failed call said.
func (a *App) toolError(c *ui.Context, part *agent.Part) {
	t := c.Theme()
	color := t.Danger
	switch part.Error {
	case context.Canceled.Error():
		color = t.TextMuted
	case permission.ErrDenied.Error():
		color = t.TextMuted
	}
	ui.Column(c).FillWidth().Background(t.Surface).Radius(6).Padding(6, 8).Children(func() {
		ui.Scroll(c).MaxHeight(200).Children(func() {
			ui.Text(c, part.Error).Font("monospace").FontSize(11).TextColor(color).Selectable()
		})
	})
}

// diffLines splits a unified diff into the lines the view draws, without
// the file headers the row already names.
func diffLines(diff string) []string {
	raw := strings.Split(strings.TrimRight(diff, "\n"), "\n")
	if len(raw) >= 2 && strings.HasPrefix(raw[0], "--- ") && strings.HasPrefix(raw[1], "+++ ") {
		raw = raw[2:]
	}
	if len(raw) > 200 {
		raw = append(raw[:200], "…")
	}
	return raw
}

// shellExit reads the exit code a shell tool appended to its output.
func shellExit(output string) (int, bool) {
	const marker = "(exit code "
	at := strings.LastIndex(output, marker)
	if at < 0 {
		return 0, false
	}
	rest := output[at+len(marker):]
	end := strings.IndexByte(rest, ')')
	if end < 0 {
		return 0, false
	}
	code, err := strconv.Atoi(strings.TrimSpace(rest[:end]))
	if err != nil {
		return 0, false
	}
	return code, true
}

// diffStats reads a unified diff's path and counts its changed lines.
func diffStats(diff string) (path string, additions, deletions int) {
	lines := strings.Split(strings.TrimRight(diff, "\n"), "\n")
	if len(lines) >= 2 && strings.HasPrefix(lines[0], "--- ") && strings.HasPrefix(lines[1], "+++ ") {
		if strings.HasPrefix(lines[0], "--- a/") {
			path = strings.TrimPrefix(lines[0], "--- a/")
		}
		lines = lines[2:]
	}
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "+"):
			additions++
		case strings.HasPrefix(line, "-"):
			deletions++
		}
	}
	return path, additions, deletions
}

// toolInputValue reads a string argument of a tool call, without the line
// breaks around it.
func toolInputValue(input, key string) string {
	var values map[string]any
	if err := json.Unmarshal([]byte(input), &values); err != nil {
		return ""
	}
	value, _ := values[key].(string)
	return strings.Trim(value, "\r\n")
}

// toolSummary is the short argument a tool row shows beside its name.
func toolSummary(tool, input string) string {
	keys := []string{"command", "path", "pattern", "query", "url"}
	switch tool {
	case "shell":
		keys = []string{"command"}
	case "read", "edit", "write":
		keys = []string{"path"}
	case "glob":
		keys = []string{"pattern", "path"}
	case "grep":
		keys = []string{"pattern", "query", "path"}
	}
	for _, key := range keys {
		if value := toolInputValue(input, key); value != "" {
			value = strings.ReplaceAll(value, "\r\n", " ")
			value = strings.ReplaceAll(value, "\n", " ")
			return strings.ReplaceAll(value, "\r", " ")
		}
	}
	return ""
}

// toolLabel names a tool in the interface.
func (a *App) toolLabel(name string) string {
	switch name {
	case "read":
		return a.text.ToolRead()
	case "glob":
		return a.text.ToolGlob()
	case "grep":
		return a.text.ToolGrep()
	case "edit":
		return a.text.ToolEdit()
	case "write":
		return a.text.ToolWrite()
	case "shell":
		return a.text.ToolShell()
	case "":
		return a.text.ToolOther()
	}
	return name
}

// draftWorkspace lets a draft choose its folder between the welcome and the
// composer.
func (a *App) draftWorkspace(c *ui.Context, conv *agent.Conversation) {
	label := a.text.NoWorkspace()
	if conv.Workspace != "" {
		label = workspaceName(conv.Workspace)
	}
	ui.Row(c).Justify(ui.Center).Children(func() {
		chip := components.Chip(c, components.ChipProps{
			Label:         label,
			LabelMaxWidth: 320,
			Chevron:       true,
			AccessLabel:   a.text.ChooseWorkspace(),
		})
		chip.PopoverMenuButton(a.workspaceMenu(conv))
	})
}

// workspaceButton shows the conversation's folder and lists the recent
// ones.
func (a *App) workspaceButton(c *ui.Context, conv *agent.Conversation) {
	t := c.Theme()
	label := a.text.NoWorkspace()
	if conv.Workspace != "" {
		label = workspaceName(conv.Workspace)
	}
	button := ui.ButtonBase(c).Height(24).Padding(0, 8).Radius(6).Label(label)
	if button.Hovered() {
		button.Background(t.Surface)
	}
	button.Children(func() {
		ui.Text(c, label).FontSize(11).TextColor(t.TextMuted).MaxLines(1).MaxWidth(130)
		ui.Text(c, "▾").FontSize(9).TextColor(t.TextMuted)
	})
	button.PopoverMenuButton(a.workspaceMenu(conv))
}

// pickWorkspace asks for a folder with the system's picker.
func (a *App) pickWorkspace(conv *agent.Conversation) {
	if a.Win == nil {
		return
	}
	win := a.Win
	title := a.text.ChooseWorkspace()
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:      win,
			Title:       title,
			DefaultPath: conv.Workspace,
			Directory:   true,
		})
		if err != nil {
			a.update(func() {
				a.chatErr = a.text.ErrWorkspace() + err.Error()
			})
			return
		}
		if len(paths) == 0 {
			return
		}
		workspace := paths[0]
		a.update(func() {
			a.chatErr = ""
			a.chooseWorkspace(conv, workspace)
		})
	}()
}

// composer maps the conversation to the composer component: its draft, what
// answers it, and the actions the buttons report.
func (a *App) composer(c *ui.Context, conv *agent.Conversation) {
	components.Composer(c, components.ComposerProps{
		Text:             &conv.Draft,
		Placeholder:      a.text.ComposerPlaceholder(),
		ModelLabel:       a.modelLabel(conv),
		ModelLive:        a.hasModel(conv),
		ModelAccessLabel: a.text.ChooseModel(),
		Busy:             conv.Streaming(),
		SendLabel:        a.text.Send(),
		StopLabel:        a.text.Stop(),
		OnSend:           func(text string) bool { return a.send(conv, text) },
		OnStop:           func() { a.stop(conv) },
		OnModel:          func() { a.openModelPicker(conv) },
		OnChange:         func(string) { a.saveDraftText(conv) },
	})
}
