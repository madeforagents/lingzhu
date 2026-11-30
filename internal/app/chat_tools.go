package app

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"lingzhu/internal/agent"
	toolpkg "lingzhu/internal/tool"

	"github.com/egoist/mygo/ui"
)

// messageActivity draws a run of thoughts and calls: a summary line for its
// calls, even a lone one, as opencode's timeline does, and thought rows when
// there are no calls. Reads and file changes named apart keep their own
// labels.
func (a *App) messageActivity(c *ui.Context, conv *agent.Conversation, parts []partRef, kind activityKind) {
	ui.Column(c).FillWidth().MaxWidth(760).AlignSelf(ui.Center).Shrink(0).Children(func() {
		if len(parts) == 0 {
			return
		}
		calls := false
		for _, part := range parts {
			if part.part.Type == agent.PartTool {
				calls = true
				break
			}
		}
		if calls {
			switch kind {
			case activityRead:
				a.activityGroup(c, conv, parts, a.readGroupLabel(parts))
			case activityFile:
				a.activityGroup(c, conv, parts, a.fileGroupLabel(parts))
			default:
				a.toolGroup(c, conv, parts)
			}
			return
		}
		if len(parts) == 1 {
			part := parts[0]
			a.reasoningRow(c, conv, part.message, part.part, part.index)
			return
		}
		a.reasoningGroup(c, conv, parts)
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
	detail := part.Output != "" || part.Diff != "" || part.Error != "" ||
		part.Status == agent.PartRunning || part.Status == agent.PartStreaming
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
		disclosure.Panel(func() { a.toolDetails(c, part, summary, key) }).FillWidth()
	})
}

// toolGroup draws a run of thoughts and calls as one line of activity,
// opening to the parts themselves. The line counts the calls, even a lone
// one, as opencode's timeline does; thoughts show once it opens.
func (a *App) toolGroup(c *ui.Context, conv *agent.Conversation, tools []partRef) {
	if len(tools) == 0 {
		return
	}
	// A question is the prompt itself, so it keeps its own row rather than
	// folding into a summary line.
	if len(tools) == 1 && tools[0].part.Type == agent.PartTool && tools[0].part.Tool == "question" {
		tool := tools[0]
		a.toolRow(c, conv, tool.message, tool.part, tool.index)
		return
	}
	a.activityGroup(c, conv, tools, a.toolGroupLabel(tools))
}

// activityGroup draws a run of calls as one line with label, opening to the
// calls and thoughts it holds.
func (a *App) activityGroup(c *ui.Context, conv *agent.Conversation, tools []partRef, label string) {
	t := c.Theme()
	first := tools[0]
	key := fmt.Sprintf("%d:g%d:%d", conv.ID, first.message.ID, first.index)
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

// readGroupLabel names the files a run of reads opened, as opencode's read
// group does, and falls back to a count when there are many.
func (a *App) readGroupLabel(tools []partRef) string {
	names := toolFileNames(tools)
	if len(names) == 0 {
		return a.text.ToolGroupRead()
	}
	if len(names) > 3 {
		return a.text.ToolGroupRead() + " " + a.groupFiles(len(names))
	}
	return a.text.ToolGroupRead() + " " + strings.Join(names, ", ")
}

// fileGroupLabel names the files a run of changes touched, and falls back to
// a count when there are many.
func (a *App) fileGroupLabel(tools []partRef) string {
	names := toolFileNames(tools)
	if len(names) == 0 {
		return a.text.ToolGroupEdit()
	}
	if len(names) > 3 {
		return a.text.ToolGroupEdit() + " " + a.groupFiles(len(names))
	}
	return a.text.ToolGroupEdit() + " " + strings.Join(names, ", ")
}

// toolFileNames lists the files a run of calls touched, once each, by name.
func toolFileNames(tools []partRef) []string {
	seen := map[string]bool{}
	var names []string
	for _, tool := range tools {
		if tool.part.Type != agent.PartTool {
			continue
		}
		path := toolInputValue(tool.part.Input, "path")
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
			switch part.ErrorKind {
			case agent.ErrorCanceled, agent.ErrorDismissed:
				canceled = true
			case agent.ErrorDenied:
				denied = true
			default:
				failed = true
			}
		}
	}
	if running {
		ui.Text(c, a.text.ToolRunning()).FontSize(11).TextColor(t.TextMuted).Shrink(0)
		if earliest := earliestToolStart(tools); earliest > 0 {
			seconds := int((c.Now().UnixMilli() - earliest) / 1000)
			if seconds > 0 {
				ui.Text(c, a.text.ElapsedSeconds(seconds)).FontSize(11).TextColor(t.TextMuted).Shrink(0)
			}
			c.After(time.Second)
		}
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

// earliestToolStart is when a group's first call began, or zero when its
// parts carry no time.
func earliestToolStart(tools []partRef) int64 {
	var earliest int64
	for _, tool := range tools {
		start := tool.part.StartedAt
		if start == 0 {
			continue
		}
		if earliest == 0 || start < earliest {
			earliest = start
		}
	}
	return earliest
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
	a.toolDuration(c, part)
	if part.Truncated {
		ui.Text(c, a.text.ToolOutputTruncated()).FontSize(10).TextColor(t.TextMuted).Shrink(0)
	}
	if expandable {
		toolArrow(c, open)
	}
}

// toolDuration says how long a call took, or how long it has run so far. A
// running call schedules a frame per second, so its count keeps up.
func (a *App) toolDuration(c *ui.Context, part *agent.Part) {
	if part.StartedAt == 0 || part.Type != agent.PartTool {
		return
	}
	t := c.Theme()
	var seconds int
	switch part.Status {
	case agent.PartRunning, agent.PartStreaming:
		seconds = int((c.Now().UnixMilli() - part.StartedAt) / 1000)
		c.After(time.Second)
	default:
		if part.CompletedAt <= part.StartedAt {
			return
		}
		seconds = int((part.CompletedAt - part.StartedAt) / 1000)
	}
	if seconds <= 0 {
		return
	}
	ui.Text(c, a.text.ElapsedSeconds(seconds)).FontSize(10).TextColor(t.TextMuted).Shrink(0)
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
		switch part.ErrorKind {
		case agent.ErrorCanceled:
			label, color = a.text.ToolCanceled(), t.TextMuted
		case agent.ErrorDenied:
			label, color = a.text.ToolDenied(), t.TextMuted
		case agent.ErrorDismissed:
			label, color = a.text.ToolDismissed(), t.TextMuted
		}
		ui.Text(c, label).FontSize(11).TextColor(color).Shrink(0)
		return
	}
	if part.Tool == "shell" && part.Status == agent.PartDone {
		if toolpkg.ShellTimedOut(part.Output) {
			ui.Text(c, a.text.ToolTimeout()).FontSize(10).TextColor(t.Danger).Shrink(0)
			return
		}
		if code, ok := toolpkg.ShellExit(part.Output); ok && code != 0 {
			ui.Text(c, a.text.ToolExit(code)).FontSize(10).TextColor(t.Danger).Shrink(0)
			return
		}
	}
	if part.Diff == "" || open {
		return
	}
	_, additions, deletions := toolpkg.DiffStats(part.Diff)
	if additions > 0 {
		ui.Text(c, "+"+strconv.Itoa(additions)).FontSize(10).TextColor(t.Success).Shrink(0)
	}
	if deletions > 0 {
		ui.Text(c, "−"+strconv.Itoa(deletions)).FontSize(10).TextColor(t.Danger).Shrink(0)
	}
}

// toolDetails hangs a call's output, diff or error under its row, along a
// quiet rail.
func (a *App) toolDetails(c *ui.Context, part *agent.Part, summary, key string) {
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
				case part.Error != "":
					a.toolError(c, part)
				case part.Diff != "":
					a.toolDiff(c, part, summary)
				case part.Output != "":
					a.toolOutput(c, part, key)
				case part.Status == agent.PartRunning || part.Status == agent.PartStreaming:
					ui.Text(c, a.text.ToolRunning()).FontSize(11).TextColor(t.TextMuted)
				}
			})
	})
}

// toolDiff shows a file's change: its path and line counts, then the diff.
func (a *App) toolDiff(c *ui.Context, part *agent.Part, summary string) {
	t := c.Theme()
	path, additions, deletions := toolpkg.DiffStats(part.Diff)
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
				for _, line := range toolpkg.DiffLines(part.Diff) {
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
// inside a bounded box rather than cutting it off. A running call follows
// its end until the user scrolls up.
func (a *App) toolOutput(c *ui.Context, part *agent.Part, key string) {
	t := c.Theme()
	ui.Column(c).FillWidth().Background(t.Surface).Radius(6).Padding(6, 8).Gap(6).Children(func() {
		if command := toolInputValue(part.Input, "command"); command != "" {
			command = strings.ReplaceAll(command, "\r\n", "\n")
			ui.Text(c, command).Font("monospace").FontSize(11).MaxLines(8).Selectable()
			ui.Box(c).FillWidth().Height(1).Background(t.Border)
		}
		scroll := a.view.scrollFor(key)
		if part.Status == agent.PartRunning || part.Status == agent.PartStreaming {
			if scroll.MaxY == 0 || scroll.Y >= scroll.MaxY {
				scroll.Y = math.MaxFloat32
			}
		}
		ui.Scroll(c).TrackScroll(scroll).MaxHeight(240).Children(func() {
			ui.Text(c, trimToolText(part.Output)).Font("monospace").FontSize(11).TextColor(t.TextMuted).Selectable()
		})
		if part.OutputPath != "" {
			ui.Text(c, a.text.ToolOutputSaved(part.OutputPath)).
				FontSize(10).
				TextColor(t.TextMuted).
				MaxLines(2).
				Selectable()
		}
	})
}

// toolError shows what a failed call said.
func (a *App) toolError(c *ui.Context, part *agent.Part) {
	t := c.Theme()
	color := t.Danger
	switch part.ErrorKind {
	case agent.ErrorCanceled, agent.ErrorDismissed, agent.ErrorDenied:
		color = t.TextMuted
	}
	ui.Column(c).FillWidth().Background(t.Surface).Radius(6).Padding(6, 8).Children(func() {
		ui.Scroll(c).MaxHeight(200).Children(func() {
			ui.Text(c, trimToolText(part.Error)).Font("monospace").FontSize(11).TextColor(color).Selectable()
		})
	})
}

// trimToolText drops the trailing line breaks a tool leaves after its last
// line, which would otherwise draw an empty line under the content.
func trimToolText(text string) string {
	return strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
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
func toolSummary(name, input string) string {
	switch name {
	case "question":
		var asked struct {
			Questions []toolpkg.QuestionPrompt `json:"questions"`
		}
		if err := json.Unmarshal([]byte(input), &asked); err == nil && len(asked.Questions) > 0 {
			return asked.Questions[0].Question
		}
		return ""
	}
	for _, key := range toolpkg.Describe(name).Summary {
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
	case "webfetch":
		return a.text.ToolWebFetch()
	case "question":
		return a.text.ToolQuestion()
	case "":
		return a.text.ToolOther()
	}
	return name
}
