package views

import (
	"fmt"

	"lingzhu/internal/assistant/agent"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// compactionRow marks where older messages were summarized, opening to the summary the model keeps in their place.
func compactionRow(host ChatHost, conv *agent.Conversation) {
	rev := host.Revision()
	key := fmt.Sprintf("%d:compaction", conv.ID)
	open := host.OpenPart(key)
	text := host.Text()
	ui.Column().
		Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center), s.NoShrink(true)).
		Children(func() {
			disclosure := ui.CollapsibleBase(open)
			row := activityRow(disclosure.Trigger, false).
				Style(
					s.Radius(6), s.Align(s.Center), s.Gap(8), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(s.Palette.SurfaceHover)),
				)
			row.Label(text.CompactionDone())
			row.Children(func() {
				ui.Text(text.CompactionDone()).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.Grow(1))
				ui.Show(
					func() bool { rev.Get(); return conv.ContextTokens > 0 },
					func() {
						ui.Text(func() string { rev.Get(); return text.ContextTokens(conv.ContextTokens) }).
							Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					},
				)
				toolArrow(open)
			})
			disclosure.Panel(func(panel ui.Element) {
				panel.Style(s.Width(s.Fill))
				ui.Column().
					Style(s.Width(s.Fill), s.Background(s.Palette.Surface), s.Radius(6), s.Padding(6, 8)).
					Children(func() {
						ui.ScrollView().Style(s.MaxHeight(320)).Children(func() {
							ui.Text(func() string { rev.Get(); return conv.Summary }).
								Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted)).
								Selectable()
						})
					})
			})
		})
}
