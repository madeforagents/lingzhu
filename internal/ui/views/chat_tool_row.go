package views

import (
	"math"
	"strconv"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"
	toolpkg "lingzhu/internal/workspace/tool"

	"github.com/egoist/mygo/ui"
)

// messageActivity draws a run of thoughts and calls as a summary line, with thought rows when there are no calls.
func messageActivity(c *ui.Context, host ChatHost, conv *agent.Conversation, parts []viewmodel.PartRef, kind viewmodel.ActivityKind) {
	ui.Column(c).FillWidth().MaxWidth(ChatColumnWidth).AlignSelf(ui.Center).Shrink(0).Children(func() {
		if len(parts) == 0 {
			return
		}
		calls := false
		for _, part := range parts {
			if part.Part.Type == agent.PartTool {
				calls = true
				break
			}
		}
		if calls {
			switch kind {
			case viewmodel.ActivityRead:
				activityGroup(c, host, conv, parts, readGroupLabel(host, parts))
			case viewmodel.ActivityFile:
				activityGroup(c, host, conv, parts, fileGroupLabel(host, parts))
			default:
				toolGroup(c, host, conv, parts)
			}
			return
		}
		if len(parts) == 1 {
			part := parts[0]
			reasoningRow(c, host, conv, part.Message, part.Part, part.Index, false)
			return
		}
		reasoningGroup(c, host, conv, parts)
	})
}

// toolRow draws one tool call as a line of activity, opening to its output, diff or error.
func toolRow(c *ui.Context, host ChatHost, conv *agent.Conversation, m *agent.Message, part *agent.Part, index int, nested bool) {
	t := c.Theme()
	key := viewmodel.PartKey(conv, viewmodel.PartRef{Message: m, Index: index, Part: part})
	label := viewmodel.ToolLabel(part.Tool, host.Text())
	summary := viewmodel.ToolSummary(part.Tool, part.Input)
	name := label
	if summary != "" {
		name += " " + summary
	}
	detail := part.Output != "" || part.Diff != "" || part.Error != "" ||
		part.Status == agent.PartRunning || part.Status == agent.PartStreaming
	open := host.OpenPart(key)

	ui.Column(c).Key(key).FillWidth().Shrink(0).Gap(0).Children(func() {
		if !detail {
			activityRow(ui.Row(c).FillWidth(), nested).
				AlignItems(ui.Center).
				Gap(8).
				Children(func() {
					toolRowText(c, host, part, label, summary, false, false)
				})
			return
		}
		disclosure := ui.CollapsibleBase(c, open)
		row := activityRow(disclosure.Trigger.FillWidth(), nested).
			Radius(6).
			AlignItems(ui.Center).
			Gap(8).
			Cursor(ui.CursorPointer)
		if row.Hovered() {
			row.Background(t.SurfaceHover)
		}
		row.Label(name)
		row.Children(func() { toolRowText(c, host, part, label, summary, true, *open) })
		holdPlaceOnChange(host, conv.ID, disclosure.Trigger)
		disclosure.Panel(func() { toolDetails(c, host, part, summary, key, nested) }).FillWidth()
	})
}

// toolRowText is the line a tool call shows: its name, what it touched, how it ended, and the arrow that opens it.
func toolRowText(c *ui.Context, host ChatHost, part *agent.Part, label, summary string, expandable, open bool) {
	t := c.Theme()
	ui.Text(c, label).FontSize(12).FontWeight(530).TextColor(t.Text).MaxLines(1).Shrink(0)
	if summary == "" {
		ui.Spacer(c)
	} else {
		text := ui.Text(c, summary).FontSize(12).TextColor(t.TextMuted).MaxLines(1).Grow(1)
		if part.Tool == "shell" {
			text.Font("monospace")
		}
	}
	toolRowStatus(c, host, part, open)
	toolDuration(c, host, part)
	if part.Truncated {
		ui.Text(c, host.Text().ToolOutputTruncated()).FontSize(11).TextColor(t.TextMuted).Shrink(0)
	}
	if expandable {
		toolArrow(c, open)
	}
}

// toolDuration says how long a finished call took.
func toolDuration(c *ui.Context, host ChatHost, part *agent.Part) {
	if part.StartedAt == 0 || part.Type != agent.PartTool || part.Status != agent.PartDone {
		return
	}
	if part.CompletedAt <= part.StartedAt {
		return
	}
	seconds := int((part.CompletedAt - part.StartedAt) / 1000)
	if seconds <= 0 {
		return
	}
	ui.Text(c, host.Text().ElapsedSeconds(seconds)).FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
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
func toolRowStatus(c *ui.Context, host ChatHost, part *agent.Part, open bool) {
	t := c.Theme()
	text := host.Text()
	switch part.Status {
	case agent.PartStreaming:
		ui.Text(c, text.ToolStreaming()).FontSize(11).TextColor(t.TextMuted).Shrink(0)
		return
	case agent.PartRunning:
		ui.Text(c, text.ToolRunning()).FontSize(11).TextColor(t.TextMuted).Shrink(0)
		return
	case agent.PartError:
		label, tone := text.ToolFailed(), components.BadgeDanger
		switch part.ErrorKind {
		case agent.ErrorCanceled:
			label, tone = text.ToolCanceled(), components.BadgeNeutral
		case agent.ErrorDenied:
			label, tone = text.ToolDenied(), components.BadgeNeutral
		case agent.ErrorDismissed:
			label, tone = text.ToolDismissed(), components.BadgeNeutral
		}
		components.Badge(c, components.BadgeProps{Label: label, Tone: tone})
		return
	}
	if part.Tool == "shell" && part.Status == agent.PartDone {
		if toolpkg.ShellTimedOut(part.Output) {
			components.Badge(c, components.BadgeProps{Label: text.ToolTimeout(), Tone: components.BadgeDanger})
			return
		}
		if code, ok := toolpkg.ShellExit(part.Output); ok && code != 0 {
			components.Badge(c, components.BadgeProps{Label: text.ToolExit(code), Tone: components.BadgeDanger})
			return
		}
	}
	if part.Diff == "" || open {
		return
	}
	_, additions, deletions := toolpkg.DiffStats(part.Diff)
	if additions > 0 {
		ui.Text(c, "+"+strconv.Itoa(additions)).FontSize(11).TextColor(t.Success).Shrink(0)
	}
	if deletions > 0 {
		ui.Text(c, "−"+strconv.Itoa(deletions)).FontSize(11).TextColor(t.Danger).Shrink(0)
	}
}

// toolOutput shows a call's output, a shell's command above it, scrolling inside a bounded box rather than cutting it off.
func toolOutput(c *ui.Context, host ChatHost, part *agent.Part, key string) {
	t := c.Theme()
	components.Panel(c, func() {
		if command := viewmodel.InputValue(part.Input, "command"); command != "" {
			command = strings.ReplaceAll(command, "\r\n", "\n")
			ui.Text(c, command).Font("monospace").FontSize(12).MaxLines(8).Selectable()
			ui.Box(c).FillWidth().Height(1).Background(t.Border)
		}
		scroll := host.ScrollState(key)
		if part.Status == agent.PartRunning || part.Status == agent.PartStreaming {
			if scroll.MaxY == 0 || scroll.Y >= scroll.MaxY {
				scroll.Y = math.MaxFloat32
			}
		}
		ui.Scroll(c).TrackScroll(scroll).MaxHeight(240).Children(func() {
			ui.Text(c, viewmodel.TrimToolText(part.Output)).Font("monospace").FontSize(12).TextColor(t.TextMuted).Selectable()
		})
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			if part.OutputID != "" {
				ui.Text(c, host.Text().ToolOutputKept()).
					FontSize(11).
					TextColor(t.TextMuted).
					MaxLines(2).
					Grow(1).
					Selectable()
			} else {
				ui.Spacer(c)
			}
			copier := host.Copier("output:"+key, viewmodel.TrimToolText(part.Output))
			if part.OutputID != "" {
				copier = host.CopierOutput("output:"+key, part.OutputID)
			}
			components.CopyButton(c, copier)
		})
	})
}

// toolError shows what a failed call said.
func toolError(c *ui.Context, host ChatHost, part *agent.Part) {
	t := c.Theme()
	color := t.Danger
	switch part.ErrorKind {
	case agent.ErrorCanceled, agent.ErrorDismissed, agent.ErrorDenied:
		color = t.TextMuted
	}
	components.Panel(c, func() {
		ui.Scroll(c).MaxHeight(200).Children(func() {
			ui.Text(c, viewmodel.TrimToolText(part.Error)).Font("monospace").FontSize(12).TextColor(color).Selectable()
		})
	})
}
