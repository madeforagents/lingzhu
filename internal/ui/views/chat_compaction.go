package views

import (
	"fmt"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// compactionRow marks where older messages were summarized, opening to the summary the model keeps in their place.
func compactionRow(host ChatHost, conv *agent.Conversation) {
	rev := host.Revision()
	key := fmt.Sprintf("%d:compaction", conv.ID)
	open := host.OpenPart(key)
	hovered := ui.NewSignal(false)
	text := host.Text()
	ui.Column().
		Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center), s.NoShrink(true)).
		Children(func() {
			disclosure := ui.CollapsibleBase(open)
			row := activityRow(disclosure.Trigger, false).
				Style(
					s.Radius(6), s.Align(s.Center), s.Gap(8),
					s.Hover(s.Background(components.OverlayHover())),
				).
				OnHover(hovered.Set)
			row.Label(text.CompactionDone())
			row.Children(func() {
				ui.Text(text.CompactionDone()).Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.TextMuted), s.Grow(1))
				ui.Show(
					func() bool { rev.Get(); return host.ContextTokens(conv) > 0 },
					func() {
						ui.Text(func() string { rev.Get(); return text.ContextTokens(host.ContextTokens(conv)) }).
							Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					},
				)
				toolArrow(open, hovered)
			})
			disclosure.Panel(func(panel ui.Element) {
				panel.Style(s.Width(s.Fill))
				ui.Column().Style(s.Width(s.Fill), s.Padding(detailsTopPadding(false), 0, 6, 0)).Children(func() {
					railColumn(func() {
						ui.ScrollView().Style(s.MaxHeight(320)).Children(func() {
							ui.Text(func() string { rev.Get(); return host.Summary(conv) }).
								Style(s.FontSize(13), s.LineHeight(1.55), s.TextColor(s.Palette.TextMuted)).
								Selectable()
						})
					})
				})
			})
		})
}
