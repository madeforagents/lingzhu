package views

import (
	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

// toolGroup draws thoughts and calls as one activity line; a lone question keeps its own row.
func toolGroup(c *ui.Context, host ChatHost, conv *agent.Conversation, tools []viewmodel.PartRef) {
	if len(tools) == 0 {
		return
	}
	if len(tools) == 1 && tools[0].Part.Type == agent.PartTool && tools[0].Part.Tool == "question" {
		tool := tools[0]
		toolRow(c, host, conv, tool.Message, tool.Part, tool.Index, false)
		return
	}
	activityGroup(c, host, conv, tools, viewmodel.ToolGroupLabel(tools, host.Text()))
}

// activityGroup draws a run of calls as one line with label, opening to the calls and thoughts it holds.
func activityGroup(c *ui.Context, host ChatHost, conv *agent.Conversation, tools []viewmodel.PartRef, label string) {
	t := c.Theme()
	first := tools[0]
	key := viewmodel.ActivityKey(conv, first)
	open := host.OpenPart(key)

	ui.Column(c).Key(key).FillWidth().Shrink(0).Gap(0).Children(func() {
		disclosure := ui.CollapsibleBase(c, open)
		row := activityRow(disclosure.Trigger.FillWidth(), false).
			Radius(6).
			AlignItems(ui.Center).
			Gap(8).
			Cursor(ui.CursorPointer)
		if row.Hovered() {
			row.Background(t.SurfaceHover)
		}
		row.Label(label)
		row.Children(func() {
			ui.Text(c, label).FontSize(12).FontWeight(530).TextColor(t.Text).MaxLines(1).Grow(1)
			toolGroupStatus(c, host, tools)
			toolArrow(c, *open)
		})
		holdPlaceOnChange(host, conv.ID, disclosure.Trigger)
		disclosure.Panel(func() { toolGroupDetails(c, host, conv, tools) }).FillWidth()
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
func toolGroupDetails(c *ui.Context, host ChatHost, conv *agent.Conversation, tools []viewmodel.PartRef) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(ChatRowPad, 0, 6, 0).Children(func() {
		ui.Column(c).FillWidth().
			Margin(0, 0, 0, 6).
			Padding(0, 0, 0, 10).
			BorderWidth(0, 0, 0, 1).
			BorderColor(t.Border).
			Gap(2).
			Children(func() {
				for _, tool := range tools {
					if tool.Part.Type == agent.PartReasoning {
						reasoningRow(c, host, conv, tool.Message, tool.Part, tool.Index, true)
						continue
					}
					toolRow(c, host, conv, tool.Message, tool.Part, tool.Index, true)
				}
			})
	})
}

// toolGroupStatus says whether a group failed, or was stopped or denied.
func toolGroupStatus(c *ui.Context, host ChatHost, tools []viewmodel.PartRef) {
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
		components.Badge(c, components.BadgeProps{Label: text.ToolFailed(), Tone: components.BadgeDanger})
		return
	}
	if canceled {
		components.Badge(c, components.BadgeProps{Label: text.ToolCanceled(), Tone: components.BadgeNeutral})
		return
	}
	if denied {
		components.Badge(c, components.BadgeProps{Label: text.ToolDenied(), Tone: components.BadgeNeutral})
		return
	}
	label := ""
	if streaming {
		label = text.ToolStreaming()
	} else if running {
		label = text.ToolRunning()
	}
	if label != "" {
		ui.Text(c, label).FontSize(11).TextColor(c.Theme().TextMuted).Shrink(0)
	}
}
