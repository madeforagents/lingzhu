package views

import (
	"fmt"

	"lingzhu/internal/assistant/agent"

	"github.com/egoist/mygo/ui"
)

// compactionRow marks where older messages were summarized, opening to the summary the model keeps in their place.
func compactionRow(c *ui.Context, host ChatHost, conv *agent.Conversation) {
	t := c.Theme()
	key := fmt.Sprintf("%d:compaction", conv.ID)
	open := host.OpenPart(key)
	text := host.Text()
	ui.Column(c).
		FillWidth().
		MaxWidth(ChatColumnWidth).
		AlignSelf(ui.Center).
		Shrink(0).
		Children(func() {
			disclosure := ui.CollapsibleBase(c, open)
			row := activityRow(disclosure.Trigger.FillWidth(), false).
				Radius(6).
				AlignItems(ui.Center).
				Gap(8).
				Cursor(ui.CursorPointer)
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			row.Label(text.CompactionDone())
			row.Children(func() {
				ui.Text(c, text.CompactionDone()).FontSize(12).TextColor(t.TextMuted).Grow(1)
				if conv.ContextTokens > 0 {
					ui.Text(c, text.ContextTokens(conv.ContextTokens)).FontSize(11).TextColor(t.TextMuted).Shrink(0)
				}
				toolArrow(c, *open)
			})
			holdPlaceOnChange(host, conv.ID, disclosure.Trigger)
			disclosure.Panel(func() {
				ui.Column(c).FillWidth().Background(t.Surface).Radius(6).Padding(6, 8).Children(func() {
					ui.Scroll(c).MaxHeight(320).Children(func() {
						ui.Text(c, conv.Summary).FontSize(12).TextColor(t.TextMuted).Selectable()
					})
				})
			}).FillWidth()
		})
}
