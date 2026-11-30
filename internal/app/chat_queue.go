package app

import (
	"time"

	"lingzhu/internal/agent"

	"github.com/egoist/mygo/ui"
)

// queuedPrompts lists the prompts waiting for the reply to end, above the
// composer.
func (a *App) queuedPrompts(c *ui.Context, conv *agent.Conversation) {
	if len(conv.Queued) == 0 {
		return
	}
	t := c.Theme()
	paused := a.queuePaused(conv)
	ui.Column(c).
		FillWidth().
		MaxWidth(840).
		AlignSelf(ui.Center).
		Padding(0, 20, 4, 20).
		Gap(4).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				title := a.text.QueueTitle(len(conv.Queued))
				if paused {
					title = a.text.QueuePaused() + " · " + title
				}
				ui.Text(c, title).FontSize(11).TextColor(t.TextMuted).Grow(1)
				if paused && !conv.Busy() {
					send := ui.ButtonBase(c).
						Height(22).
						Padding(0, 8).
						Radius(5).
						Label(a.text.QueueSend()).
						Background(t.Surface)
					if send.Hovered() {
						send.Background(t.SurfaceHover)
					}
					send.Children(func() {
						ui.Text(c, a.text.QueueSend()).FontSize(11).TextColor(t.Text)
					})
					if send.Clicked() {
						a.sendQueued(conv)
					}
				}
			})
			ui.Scroll(c).FillWidth().MaxHeight(160).Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					for i, text := range append([]string(nil), conv.Queued...) {
						index := i
						row := ui.Row(c).
							FillWidth().
							AlignItems(ui.Center).
							Padding(4, 8).
							Gap(8).
							Radius(6).
							Background(t.Surface)
						row.Children(func() {
							ui.Text(c, text).
								FontSize(12).
								TextColor(t.Text).
								MaxLines(2).
								Grow(1)
							sendNow := ui.ButtonBase(c).
								Height(18).
								Padding(0, 5).
								Radius(4).
								Label(a.text.QueueSendNow())
							if sendNow.Hovered() {
								sendNow.Background(t.Text.Alpha(0.08))
							}
							sendNow.Children(func() {
								ui.Text(c, a.text.QueueSendNow()).FontSize(10).TextColor(t.TextMuted)
							})
							if sendNow.Clicked() {
								a.steerQueued(conv, index)
							}
							remove := ui.ButtonBase(c).
								Size(18, 18).
								Radius(4).
								Label(a.text.QueueRemove())
							if remove.Hovered() {
								remove.Background(t.Text.Alpha(0.08))
							}
							remove.Children(func() {
								ui.Text(c, "×").FontSize(13).TextColor(t.TextMuted)
							})
							if remove.Clicked() {
								a.removeQueued(conv, index)
							}
						})
					}
				})
			})
		})
}

// compactingRow says that the old history is being summarized.
func (a *App) compactingRow(c *ui.Context, conv *agent.Conversation) {
	if !conv.Compacting {
		return
	}
	t := c.Theme()
	ui.Row(c).
		FillWidth().
		MaxWidth(760).
		AlignSelf(ui.Center).
		Padding(0, 20, 0, 20).
		Gap(6).
		Children(func() {
			ui.Text(c, a.text.CompactingContext()).FontSize(11).TextColor(t.TextMuted)
		})
	c.After(500 * time.Millisecond)
}
