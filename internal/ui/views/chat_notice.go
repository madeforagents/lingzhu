package views

import (
	"fmt"

	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// noticeLine draws a background result as one quiet line, which reveals the call that started it.
func noticeLine(host ChatHost, convID uint64, m *viewmodel.Message, part *viewmodel.Part, list *ui.ListElement[*ChatRow, any]) {
	key := fmt.Sprintf("%d:notice:%d", convID, m.ID)
	open := host.OpenPart(key)
	color := s.Palette.Text
	switch part.Outcome {
	case viewmodel.NoticeFailed:
		color = s.Palette.Danger
	case viewmodel.NoticeStopped:
		color = s.Palette.Warning
	}
	clickable := part.ToolCallID != "" || part.Output != ""
	ui.Column().Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center)).Children(func() {
		row := activityRow(ui.Row().Style(s.Width(s.Fill)), false).
			Style(s.Align(s.Center), s.Gap(8), s.Radius(6), ui.Animate(&ui.Transition{Animation: fadeAnimation, Opacity: true}), s.Enter(s.Opacity(0)))
		if clickable {
			row.Style(
				s.Hover(s.Background(components.OverlayHover())),
			).Role(ui.RoleButton).Label(part.Text + " " + part.Input)
			row.OnClick(func() {
				if index, ok := host.RevealCall(convID, part.ToolCallID); ok {
					list.ScrollTo(index, s.Start)
					return
				}
				open.Set(!open.Peek())
			})
		}
		row.Children(func() {
			components.MarkIcon(part.Outcome).Style(s.NoShrink(true))
			ui.Text(part.Text).Style(s.FontSize(13), s.FontWeight(440), s.TextColor(color), s.NoShrink(true))
			ui.Text("·").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
			ui.Text(part.Input).
				Style(s.Font("monospace"), s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxLines(1), s.Grow(1))
		})
		ui.Show(
			func() bool { return open.Get() && part.ToolCallID == "" },
			func() { noticeOutput(host, part) },
		)
	})
}

// noticeOutput shows a notice's output when its call is no longer in the timeline.
func noticeOutput(host ChatHost, part *viewmodel.Part) {
	output := part.Output
	if output == "" && part.OutputID != "" {
		output = host.OutputText(part.OutputID)
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(0, 0, ChatRowPad, 0)).Children(func() {
		components.Panel(func() {
			if output != "" {
				ui.Text(output).
					Style(s.Font("monospace"), s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxLines(10)).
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
