package views

import (
	"fmt"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// noticeLine draws a background result as one quiet line, which reveals the call that started it.
func noticeLine(host ChatHost, conv *agent.Conversation, m *agent.Message, part *agent.Part, list *ui.ListElement[viewmodel.Row, any]) {
	key := fmt.Sprintf("%d:notice:%d", conv.ID, m.ID)
	open := host.OpenPart(key)
	color := s.Palette.Text
	switch part.Outcome {
	case agent.NoticeFailed:
		color = s.Palette.Danger
	case agent.NoticeStopped:
		color = s.Palette.Warning
	}
	clickable := part.ToolCallID != "" || part.Output != ""
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center)).Children(func() {
		row := activityRow(ui.Row().Style(s.Width(s.Fill)), false).
			Style(s.Align(s.Center), s.Gap(8), s.Radius(6))
		if clickable {
			row.Style(
				s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.SurfaceHover)),
			).Role(ui.RoleButton).Label(part.Text + " " + part.Input)
			row.OnClick(func() {
				if index, ok := host.RevealCall(conv, part.ToolCallID); ok {
					list.ScrollTo(index, s.Start)
					return
				}
				open.Set(!open.Peek())
			})
		}
		row.Children(func() {
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(color), s.NoShrink(true))
			ui.Text(part.Text).Style(s.FontSize(12), s.FontWeight(530), s.TextColor(color), s.NoShrink(true))
			ui.Text("·").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			ui.Text(part.Input).
				Style(s.Font("monospace"), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Grow(1))
		})
		ui.Show(
			func() bool { return open.Get() && part.ToolCallID == "" },
			func() { noticeOutput(host, part) },
		)
	})
}

// noticeOutput shows a notice's output when its call is no longer in the timeline.
func noticeOutput(host ChatHost, part *agent.Part) {
	output := part.Output
	if output == "" && part.OutputID != "" {
		output = host.OutputText(part.OutputID)
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(0, 0, ChatRowPad, 0)).Children(func() {
		ui.Column().
			Style(s.Width(s.Fill), s.Padding(6, 8), s.Gap(4), s.Radius(6), s.Background(s.Palette.Surface)).
			Children(func() {
				if output != "" {
					ui.Text(output).
						Style(s.Font("monospace"), s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.MaxLines(10)).
						Selectable()
				}
				if part.OutputID != "" {
					ui.Text(host.Text().ToolOutputKept()).
						Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(2)).
						Selectable()
				}
			})
	})
}
