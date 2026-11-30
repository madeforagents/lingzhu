package app

import (
	"fmt"

	"lingzhu/internal/agent"

	"github.com/egoist/mygo/ui"
)

// compactionRow marks where older messages were summarized, opening to the
// summary the model keeps in their place.
func (a *App) compactionRow(c *ui.Context, conv *agent.Conversation) {
	t := c.Theme()
	key := fmt.Sprintf("%d:compaction", conv.ID)
	open := a.view.openPart(key)
	ui.Column(c).
		FillWidth().
		MaxWidth(760).
		AlignSelf(ui.Center).
		Shrink(0).
		Children(func() {
			disclosure := ui.CollapsibleBase(c, open)
			row := disclosure.Trigger.
				FillWidth().
				MinHeight(28).
				Padding(0, 6).
				Radius(6).
				AlignItems(ui.Center).
				Gap(8).
				Cursor(ui.CursorPointer)
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			row.Label(a.text.CompactionDone())
			row.Children(func() {
				ui.Text(c, a.text.CompactionDone()).FontSize(11).TextColor(t.TextMuted).Grow(1)
				if conv.ContextTokens > 0 {
					ui.Text(c, a.text.ContextTokens(conv.ContextTokens)).FontSize(10).TextColor(t.TextMuted).Shrink(0)
				}
				toolArrow(c, *open)
			})
			disclosure.Panel(func() {
				ui.Column(c).FillWidth().Background(t.Surface).Radius(6).Padding(6, 8).Children(func() {
					ui.Scroll(c).MaxHeight(320).Children(func() {
						ui.Text(c, conv.Summary).FontSize(12).TextColor(t.TextMuted).Selectable()
					})
				})
			}).FillWidth()
		})
}
