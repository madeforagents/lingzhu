package views

import (
	"lingzhu/internal/assistant/agent"

	"github.com/egoist/mygo/ui"
)

// queuedPrompts lists the prompts waiting for the reply to end, above the composer.
func queuedPrompts(c *ui.Context, host ChatHost, conv *agent.Conversation) {
	if len(conv.Queued) == 0 {
		return
	}
	t := c.Theme()
	text := host.Text()
	paused := host.QueuePaused(conv)
	chatColumn(c, 0, 4, func() {
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				title := text.QueueTitle(len(conv.Queued))
				if paused {
					title = text.QueuePaused() + " · " + title
				}
				ui.Text(c, title).FontSize(12).TextColor(t.TextMuted).Grow(1)
				if paused && !conv.Busy() {
					send := ui.ButtonBase(c).
						Height(22).
						Padding(0, 8).
						Radius(6).
						Label(text.QueueSend()).
						Background(t.Surface)
					if send.Hovered() {
						send.Background(t.SurfaceHover)
					}
					send.Children(func() {
						ui.Text(c, text.QueueSend()).FontSize(12).TextColor(t.Text)
					})
					if send.Clicked() {
						host.SendQueued(conv)
					}
				}
			})
			ui.Scroll(c).FillWidth().MaxHeight(160).Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					for i, queued := range append([]string(nil), conv.Queued...) {
						index := i
						row := ui.Row(c).
							FillWidth().
							AlignItems(ui.Center).
							Padding(4, 8).
							Gap(8).
							Radius(6).
							Background(t.Surface)
						row.Children(func() {
							ui.Text(c, queued).
								FontSize(12).
								TextColor(t.Text).
								MaxLines(2).
								Grow(1)
							sendNow := ui.ButtonBase(c).
								Height(18).
								Padding(0, 5).
								Radius(6).
								Label(text.QueueSendNow())
							if sendNow.Hovered() {
								sendNow.Background(t.Text.Alpha(0.08))
							}
							sendNow.Children(func() {
								ui.Text(c, text.QueueSendNow()).FontSize(11).TextColor(t.TextMuted)
							})
							if sendNow.Clicked() {
								host.SteerQueued(conv, index)
							}
							remove := ui.ButtonBase(c).
								Size(18, 18).
								Radius(6).
								Label(text.QueueRemove())
							if remove.Hovered() {
								remove.Background(t.Text.Alpha(0.08))
							}
							remove.Children(func() {
								ui.Text(c, "×").FontSize(12).TextColor(t.TextMuted)
							})
							if remove.Clicked() {
								host.RemoveQueued(conv, index)
							}
						})
					}
				})
			})
		})
	})
}
