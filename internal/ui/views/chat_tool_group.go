package views

import (
	"strings"

	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// holdOnToggle keeps the pressed disclosure's place while it opens or shuts off the end of the timeline.
func holdOnToggle(host ChatHost, convID uint64, open *ui.Signal[bool]) {
	ui.Watch(open.Get, func(now, prev bool) {
		if now != prev {
			host.HoldTimeline(convID)
		}
	})
}

// toolGroup draws thoughts and calls as one activity line; a lone question keeps its own row.
func toolGroup(host ChatHost, convID uint64, tools []viewmodel.PartRef) {
	if len(tools) == 0 {
		return
	}
	if len(tools) == 1 && tools[0].Part.Type == viewmodel.PartTool && tools[0].Part.Tool == "question" {
		tool := tools[0]
		toolRow(host, convID, tool.Message, tool.Part, tool.Index, false)
		return
	}
	activityGroup(host, convID, tools, viewmodel.ToolGroupLabel(tools, host.Text()))
}

// activityGroup draws a run of calls as one line with label, opening to the calls and thoughts it holds.
func activityGroup(host ChatHost, convID uint64, tools []viewmodel.PartRef, label string) {
	first := tools[0]
	key := viewmodel.ActivityKey(convID, first)
	open := host.OpenPart(key)
	holdOnToggle(host, convID, open)
	hovered := ui.NewSignal(false)

	ui.Column().Key(key).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(0)).Children(func() {
		disclosure := ui.CollapsibleBase(open)
		row := activityRow(disclosure.Trigger, false).
			Style(
				s.Radius(6), s.Align(s.Center), s.Gap(8),
				s.Hover(s.Background(components.OverlayHover())),
			).
			OnHover(hovered.Set)
		row.Label(label)
		row.Children(func() {
			verb, detail, _ := strings.Cut(label, " ")
			ui.Spans(func() []ui.Span {
				spans := []ui.Span{{Text: verb, Style: s.TextColor(s.Palette.TextMuted)}}
				if detail != "" {
					spans = append(spans, ui.Span{Text: " " + detail, Style: s.TextColor(s.Palette.Text)})
				}
				return spans
			}).Style(s.FontSize(13), s.FontWeight(440), s.MaxLines(1), s.Grow(1))
			toolGroupStatus(host, tools)
			toolArrow(open, hovered)
		})
		disclosure.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill))
			toolGroupDetails(host, convID, tools)
		})
	})
}

// readGroupLabel names the files a run of reads opened, and falls back to a count when there are many.
func readGroupLabel(host ChatHost, tools []viewmodel.PartRef) string {
	return viewmodel.ReadGroupLabel(viewmodel.ToolFileNames(tools), host.Text())
}

// fileGroupLabel names the files a run of changes touched, and falls back to a count when there are many.
func fileGroupLabel(host ChatHost, tools []viewmodel.PartRef) string {
	return viewmodel.FileGroupLabel(viewmodel.ToolFileNames(tools), host.Text())
}

// toolGroupDetails lists a group's calls and thoughts along the rail, each a row of its own.
func toolGroupDetails(host ChatHost, convID uint64, tools []viewmodel.PartRef) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(ChatRowPad, 0, 6, 0)).Children(func() {
		railColumn(func() {
			for _, tool := range tools {
				if tool.Part.Type == viewmodel.PartReasoning {
					reasoningRow(host, convID, tool.Message, tool.Part, tool.Index, true)
					continue
				}
				toolRow(host, convID, tool.Message, tool.Part, tool.Index, true)
			}
		})
	})
}

// toolGroupStatus says whether a group is working, or failed, or was stopped or denied.
func toolGroupStatus(host ChatHost, tools []viewmodel.PartRef) {
	failed, canceled, denied := false, false, false
	streaming, running := false, false
	for _, tool := range tools {
		part := tool.Part
		if part.Type != viewmodel.PartTool {
			continue
		}
		switch part.Status {
		case viewmodel.PartStreaming:
			streaming = true
		case viewmodel.PartRunning:
			running = true
		case viewmodel.PartError:
			switch part.ErrorKind {
			case viewmodel.ErrorCanceled, viewmodel.ErrorDismissed:
				canceled = true
			case viewmodel.ErrorDenied:
				denied = true
			default:
				failed = true
			}
		}
	}
	text := host.Text()
	if failed {
		components.Badge(components.BadgeProps{Label: text.ToolFailed(), Tone: components.BadgeDanger})
		return
	}
	if canceled {
		components.Badge(components.BadgeProps{Label: text.ToolCanceled(), Tone: components.BadgeNeutral})
		return
	}
	if denied {
		components.Badge(components.BadgeProps{Label: text.ToolDenied(), Tone: components.BadgeNeutral})
		return
	}
	if streaming || running {
		ui.Spinner().Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.TextMuted))
	}
}
