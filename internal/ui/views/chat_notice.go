package views

import (
	"fmt"

	"lingzhu/internal/assistant/agent"

	"github.com/egoist/mygo/ui"
)

// noticeLine draws a background result as one quiet line, which reveals the call that started it.
func noticeLine(c *ui.Context, host ChatHost, conv *agent.Conversation, m *agent.Message, part *agent.Part) {
	t := c.Theme()
	key := fmt.Sprintf("%d:notice:%d", conv.ID, m.ID)
	open := host.OpenPart(key)
	color := t.Text
	switch part.Outcome {
	case agent.NoticeFailed:
		color = t.Danger
	case agent.NoticeStopped:
		color = t.Warning
	}
	clickable := part.ToolCallID != "" || part.Output != ""
	ui.Column(c).FillWidth().MaxWidth(ChatColumnWidth).AlignSelf(ui.Center).Children(func() {
		row := activityRow(ui.Row(c).FillWidth(), false).
			AlignItems(ui.Center).
			Gap(8).
			Radius(6)
		if clickable {
			row.Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(part.Text + " " + part.Input)
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			row.OnClick(func() {
				if host.RevealCall(conv, part.ToolCallID) {
					return
				}
				*open = !*open
				host.Invalidate()
			})
		}
		row.Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(color).Shrink(0)
			ui.Text(c, part.Text).FontSize(12).FontWeight(530).TextColor(color).Shrink(0)
			ui.Text(c, "·").FontSize(12).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, part.Input).
				Font("monospace").
				FontSize(12).
				TextColor(t.TextMuted).
				MaxLines(1).
				Grow(1)
		})
		if *open && part.ToolCallID == "" {
			noticeOutput(c, host, part)
		}
	})
}

// noticeOutput shows a notice's output when its call is no longer in the timeline.
func noticeOutput(c *ui.Context, host ChatHost, part *agent.Part) {
	t := c.Theme()
	output := part.Output
	if output == "" && part.OutputID != "" {
		output = host.OutputText(part.OutputID)
	}
	ui.Column(c).FillWidth().Padding(0, 0, ChatRowPad, 0).Children(func() {
		ui.Column(c).
			FillWidth().
			Padding(6, 8).
			Gap(4).
			Radius(6).
			Background(t.Surface).
			Children(func() {
				if output != "" {
					ui.Text(c, output).
						Font("monospace").
						FontSize(12).
						TextColor(t.TextMuted).
						MaxLines(10).
						Selectable()
				}
				if part.OutputID != "" {
					ui.Text(c, host.Text().ToolOutputKept()).
						FontSize(11).
						TextColor(t.TextMuted).
						MaxLines(2).
						Selectable()
				}
			})
	})
}
