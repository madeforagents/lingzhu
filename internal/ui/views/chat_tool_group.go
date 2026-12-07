package views

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toolGroup draws thoughts and calls as one activity line; a lone question keeps its own row.
func toolGroup(host ChatHost, conv *agent.Conversation, tools []viewmodel.PartRef) {
	if len(tools) == 0 {
		return
	}
	if len(tools) == 1 && tools[0].Part.Type == agent.PartTool && tools[0].Part.Tool == "question" {
		tool := tools[0]
		toolRow(host, conv, tool.Message, tool.Part, tool.Index, false)
		return
	}
	activityGroup(host, conv, tools, viewmodel.ToolGroupLabel(tools, host.Text()))
}

// activityGroup draws a run of calls as one line with label, opening to the calls and thoughts it holds.
func activityGroup(host ChatHost, conv *agent.Conversation, tools []viewmodel.PartRef, label string) {
	first := tools[0]
	key := viewmodel.ActivityKey(conv, first)
	open := host.OpenPart(key)

	ui.Column().Key(key).Style(s.Width(s.Fill), s.NoShrink(true), s.Gap(0)).Children(func() {
		disclosure := ui.CollapsibleBase(open)
		row := activityRow(disclosure.Trigger, false).
			Style(
				s.Radius(6), s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer),
				s.Hover(s.Background(s.Palette.SurfaceHover)),
			)
		row.Label(label)
		row.Children(func() {
			ui.Text(label).Style(s.FontSize(12), s.FontWeight(530), s.TextColor(s.Palette.Text), s.MaxLines(1), s.Grow(1))
			toolGroupStatus(host, tools)
			toolArrow(open)
		})
		disclosure.Panel(func(panel ui.Element) {
			panel.Style(s.Width(s.Fill))
			toolGroupDetails(host, conv, tools)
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

// toolGroupDetails lists a group's calls and thoughts, each a row of its own.
func toolGroupDetails(host ChatHost, conv *agent.Conversation, tools []viewmodel.PartRef) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(ChatRowPad, 0, 6, 0)).Children(func() {
		ui.Column().
			Style(
				s.Width(s.Fill), s.Margin(0, 0, 0, 6), s.Padding(0, 0, 0, 10),
				s.BorderColor(s.Palette.Border), s.Gap(2), s.BorderWidth(0, 0, 0, 1),
			).
			Children(func() {
				for _, tool := range tools {
					if tool.Part.Type == agent.PartReasoning {
						reasoningRow(host, conv, tool.Message, tool.Part, tool.Index, true)
						continue
					}
					toolRow(host, conv, tool.Message, tool.Part, tool.Index, true)
				}
			})
	})
}

// toolGroupStatus says whether a group failed, or was stopped or denied.
func toolGroupStatus(host ChatHost, tools []viewmodel.PartRef) {
	failed, canceled, denied := false, false, false
	streaming, running := false, false
	for _, tool := range tools {
		part := tool.Part
		if part.Type != agent.PartTool {
			continue
		}
		switch part.Status {
		case agent.PartStreaming:
			streaming = true
		case agent.PartRunning:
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
	label := ""
	if streaming {
		label = text.ToolStreaming()
	} else if running {
		label = text.ToolRunning()
	}
	if label != "" {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	}
}
