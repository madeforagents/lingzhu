package views

import (
	"math"
	"strconv"
	"strings"

	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// messageActivity draws a run of thoughts and calls as a summary line, with thought rows when there are no calls.
func messageActivity(host ChatHost, convID uint64, parts []viewmodel.PartRef, kind viewmodel.ActivityKind) {
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center), s.NoShrink(true)).Children(func() {
		if len(parts) == 0 {
			return
		}
		calls := false
		for _, part := range parts {
			if part.Part.Type == viewmodel.PartTool {
				calls = true
				break
			}
		}
		if calls {
			switch kind {
			case viewmodel.ActivityRead:
				activityGroup(host, convID, parts, readGroupLabel(host, parts))
			case viewmodel.ActivityFile:
				activityGroup(host, convID, parts, fileGroupLabel(host, parts))
			default:
				toolGroup(host, convID, parts)
			}
			return
		}
		if len(parts) == 1 {
			part := parts[0]
			reasoningRow(host, convID, part.Message, part.Part, part.Index, false)
			return
		}
		reasoningGroup(host, convID, parts)
	})
}

// toolRow draws one tool call as a line of activity, opening to its output, diff or error.
func toolRow(host ChatHost, convID uint64, m *viewmodel.Message, part *viewmodel.Part, index int, nested bool) {
	key := viewmodel.PartKey(convID, viewmodel.PartRef{Message: m, Index: index, Part: part})
	label := viewmodel.ToolLabel(part.Tool, host.Text())
	summary := viewmodel.ToolSummary(part.Tool, part.Input)
	name := label
	if summary != "" {
		name += " " + summary
	}
	detail := part.Output != "" || part.Diff != "" || part.Error != "" ||
		part.Status == viewmodel.PartRunning || part.Status == viewmodel.PartStreaming
	open := host.OpenPart(key)
	hovered := ui.NewSignal(false)

	ui.Column().Key(key).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(0)).Children(func() {
		if !detail {
			activityRow(ui.Row().Style(s.Width(s.Fill)), nested).
				Style(s.Align(s.Center), s.Gap(8)).
				Children(func() {
					toolRowText(host, part, label, summary, false, open, hovered)
				})
			return
		}
		disclosure := ui.CollapsibleBase(open)
		row := activityRow(disclosure.Trigger, nested).
			Style(s.Radius(6), s.Align(s.Center), s.Gap(8)).
			OnHover(hovered.Set)
		row.Label(name)
		row.Children(func() { toolRowText(host, part, label, summary, true, open, hovered) })
		disclosure.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill))
			toolDetails(host, convID, m, part, summary, key, nested)
		})
	})
}

// toolRowText is the line a tool call shows: its name, what it touched, how it ended, and the arrow that opens it.
func toolRowText(host ChatHost, part *viewmodel.Part, label, summary string, expandable bool, open *ui.Signal[bool], hovered *ui.Signal[bool]) {
	pending := part.Status == viewmodel.PartRunning || part.Status == viewmodel.PartStreaming
	if pending {
		ui.Spinner().Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
		components.Shimmer(components.ShimmerProps{
			Text:       label,
			Base:       s.Palette.TextMuted,
			Peak:       s.Palette.Text,
			FontSize:   13,
			FontWeight: 440,
		}).Style(s.FontSize(13), s.FontWeight(440), s.NoShrink(true))
	} else {
		ui.Text(label).Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.NoShrink(true))
	}
	if summary == "" {
		ui.Spacer()
	} else {
		text := ui.Text(summary).Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.Text), s.MaxLines(1), s.Grow(1))
		if part.Tool == "shell" {
			text.Style(s.Font("monospace"))
		}
	}
	toolRowStatus(host, part, open)
	toolDuration(host, part)
	if part.Truncated {
		ui.Text(host.Text().ToolOutputTruncated()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	}
	if expandable {
		toolArrow(open, hovered)
	}
}

// toolDuration says how long a finished call took.
func toolDuration(host ChatHost, part *viewmodel.Part) {
	if part.StartedAt == 0 || part.Type != viewmodel.PartTool || part.Status != viewmodel.PartDone {
		return
	}
	if part.CompletedAt <= part.StartedAt {
		return
	}
	seconds := int((part.CompletedAt - part.StartedAt) / 1000)
	if seconds <= 0 {
		return
	}
	ui.Text(host.Text().ElapsedSeconds(seconds)).
		ContentTransition(ui.ContentTransition{Numeric: true, Animation: slideAnimation}).
		Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
}

// toolArrow draws the chevron that opens a tool row, which shows while the pointer is on the row or while it is open.
func toolArrow(open *ui.Signal[bool], hovered *ui.Signal[bool]) {
	components.SmallIcon("chevron-right").Style(s.NoShrink(true), s.TextColor(s.Palette.TextMuted), s.Dynamic(func() s.Attr {
		turn := s.Rotate(0)
		if open.Get() {
			turn = s.Rotate(90)
		}
		return s.Of(turn, s.Invisible(func() bool { return !hovered.Get() && !open.Get() }))
	})).Style(ui.Animate(&ui.Transition{Animation: slideAnimation, Pose: true}))
}

// toolRowStatus says how a call ended, or counts a diff while it is closed.
func toolRowStatus(host ChatHost, part *viewmodel.Part, open *ui.Signal[bool]) {
	text := host.Text()
	if part.Status == viewmodel.PartError {
		label, tone := text.ToolFailed(), components.BadgeDanger
		switch part.ErrorKind {
		case viewmodel.ErrorCanceled:
			label, tone = text.ToolCanceled(), components.BadgeNeutral
		case viewmodel.ErrorDenied:
			label, tone = text.ToolDenied(), components.BadgeNeutral
		case viewmodel.ErrorDismissed:
			label, tone = text.ToolDismissed(), components.BadgeNeutral
		}
		components.Badge(components.BadgeProps{Label: label, Tone: tone})
		return
	}
	if part.Tool == "shell" && part.Status == viewmodel.PartDone {
		if viewmodel.ShellTimedOut(part.Output) {
			components.Badge(components.BadgeProps{Label: text.ToolTimeout(), Tone: components.BadgeDanger})
			return
		}
		if code, ok := viewmodel.ShellExit(part.Output); ok && code != 0 {
			components.Badge(components.BadgeProps{Label: text.ToolExit(code), Tone: components.BadgeDanger})
			return
		}
	}
	if part.Diff == "" {
		return
	}
	_, additions, deletions := viewmodel.DiffStats(part.Diff)
	ui.Show(
		func() bool { return !open.Get() },
		func() {
			if additions > 0 {
				ui.Text("+"+strconv.Itoa(additions)).
					ContentTransition(ui.ContentTransition{Numeric: true, Animation: slideAnimation}).
					Style(s.FontSize(11), s.TextColor(s.Palette.Success), s.NoShrink(true))
			}
			if deletions > 0 {
				ui.Text("−"+strconv.Itoa(deletions)).
					ContentTransition(ui.ContentTransition{Numeric: true, Animation: slideAnimation}).
					Style(s.FontSize(11), s.TextColor(s.Palette.Danger), s.NoShrink(true))
			}
		},
	)
}

// toolOutput shows a call's output, a shell's command above it, scrolling inside a bounded box rather than cutting it off.
func toolOutput(host ChatHost, part *viewmodel.Part, key string) {
	components.Panel(func() {
		if command := viewmodel.InputValue(part.Input, "command"); command != "" {
			command = strings.ReplaceAll(command, "\r\n", "\n")
			ui.Text(command).Style(s.Font("monospace"), s.FontSize(13), s.MaxLines(8)).Selectable()
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		}
		scroll := host.ScrollState(key)
		if part.Status == viewmodel.PartRunning || part.Status == viewmodel.PartStreaming {
			ui.Effect(func() {
				y, maxY := scroll.Y(), scroll.MaxY()
				if maxY == 0 || y >= maxY-4 {
					scroll.ScrollTo(0, math.MaxFloat32)
				}
			})
		}
		ui.ScrollView().TrackScroll(scroll).Style(s.MaxHeight(240)).Children(func() {
			ui.Text(viewmodel.TrimToolText(part.Output)).Style(s.Font("monospace"), s.FontSize(13), s.TextColor(s.Palette.TextMuted)).Selectable()
		})
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			if part.OutputID != "" {
				ui.Text(host.Text().ToolOutputKept()).
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(2), s.Grow(1)).
					Selectable()
			} else {
				ui.Spacer()
			}
			copier := host.Copier("output:"+key, viewmodel.TrimToolText(part.Output))
			if part.OutputID != "" {
				copier = host.CopierOutput("output:"+key, part.OutputID)
			}
			components.CopyButton(copier)
		})
	})
}

// toolError shows what a failed call said.
func toolError(part *viewmodel.Part) {
	color := s.Palette.Danger
	switch part.ErrorKind {
	case viewmodel.ErrorCanceled, viewmodel.ErrorDismissed, viewmodel.ErrorDenied:
		color = s.Palette.TextMuted
	}
	components.Panel(func() {
		ui.ScrollView().Style(s.MaxHeight(200)).Children(func() {
			ui.Text(viewmodel.TrimToolText(part.Error)).Style(s.Font("monospace"), s.FontSize(13), s.TextColor(color)).Selectable()
		})
	})
}
