package views

import (
	"strconv"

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
	chatColumn(c, 0, 6, func() {
		panel := ui.Column(c).
			FillWidth().
			Padding(8).
			Gap(6).
			Radius(10).
			Background(t.Background).
			Border(1, t.Border)
		if t.Dark {
			panel.Shadow(0, 4, 18, 0, ui.RGBA(0, 0, 0, 0.35))
		} else {
			panel.Shadow(0, 4, 18, 0, ui.RGBA(0, 0, 0, 0.06))
		}
		panel.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				dot := t.Success
				if paused {
					dot = t.Warning
				}
				ui.Box(c).Size(6, 6).Radius(3).Background(dot).AccessHidden(true)
				title := text.QueueTitle(len(conv.Queued))
				if paused {
					title = text.QueuePaused() + " · " + title
				}
				ui.Text(c, title).FontSize(12).FontWeight(500).TextColor(t.TextMuted).Grow(1)
				if paused && !conv.Busy() {
					send := ui.ButtonBase(c).
						Height(24).
						Padding(0, 8).
						Radius(6).
						Label(text.QueueSend()).
						Background(t.Surface)
					if send.Hovered() {
						send.Background(t.SurfaceHover)
					}
					send.Children(func() {
						ui.Text(c, text.QueueSend()).FontSize(11).TextColor(t.Text)
					})
					send.OnClick(func() { host.SendQueued(conv) })
				}
			})
			ui.Scroll(c).FillWidth().MaxHeight(148).Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					for i, queued := range append([]string(nil), conv.Queued...) {
						queuedPromptRow(c, host, conv, queued, i)
					}
				})
			})
		})
	})
}

// queuedPromptRow draws one queued prompt with its position and actions.
func queuedPromptRow(c *ui.Context, host ChatHost, conv *agent.Conversation, queued string, index int) {
	t := c.Theme()
	text := host.Text()
	row := ui.Row(c).
		FillWidth().
		AlignItems(ui.Center).
		Padding(6, 8).
		Gap(8).
		Radius(7).
		Background(t.Surface)
	if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	row.Children(func() {
		ui.Box(c).Size(20, 20).Radius(6).Background(t.Text.Alpha(0.06)).Center().AccessHidden(true).Children(func() {
			ui.Text(c, strconv.Itoa(index+1)).FontSize(10).FontWeight(600).TextColor(t.TextMuted)
		})
		ui.Text(c, queued).
			FontSize(12).
			TextColor(t.Text).
			MaxLines(2).
			Grow(1)
		steer := ui.ButtonBase(c).
			Height(24).
			Padding(0, 8).
			Radius(6).
			Label(text.QueueSendNow()).
			Tooltip(text.QueueSteerHint())
		if steer.Hovered() {
			steer.Background(t.Text.Alpha(0.08))
		}
		steer.Children(func() {
			ui.Text(c, text.QueueSendNow()).FontSize(11).FontWeight(500).TextColor(t.Text)
		})
		steer.OnClick(func() { host.SteerQueued(conv, index) })
		remove := ui.ButtonBase(c).
			Size(24, 24).
			Radius(6).
			Label(text.QueueRemove()).
			Tooltip(text.QueueRemove())
		if remove.Hovered() {
			remove.Background(t.Danger.Alpha(0.10))
		}
		remove.Children(func() {
			ui.Text(c, "×").FontSize(14).TextColor(t.TextMuted)
		})
		remove.OnClick(func() { host.RemoveQueued(conv, index) })
	})
}
