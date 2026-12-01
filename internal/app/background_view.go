package app

import (
	"fmt"

	"lingzhu/internal/agent"
	"lingzhu/internal/job"

	"github.com/egoist/mygo/ui"
)

// backgroundTasks floats one chip above the composer naming the running commands, with a panel that stops them.
func (a *App) backgroundTasks(c *ui.Context, conv *agent.Conversation) {
	if a.jobs == nil {
		return
	}
	if a.view.jobsConv != conv.ID {
		a.view.jobsConv, a.view.jobsOpen = conv.ID, false
	}
	jobs := a.jobs.Running(conv.ID)
	if len(jobs) == 0 {
		a.view.jobsOpen = false
		return
	}
	t := c.Theme()
	ui.Row(c).
		FillWidth().
		MaxWidth(840).
		AlignSelf(ui.Center).
		Padding(0, 20, 6, 20).
		Children(func() {
			chip := ui.ButtonBase(c).
				Height(28).
				Padding(0, 12).
				Radius(8).
				Label(a.text.BackgroundTasks(len(jobs))).
				Background(t.Surface).
				Border(1, t.Border)
			if chip.Hovered() || a.view.jobsOpen {
				chip.Background(t.SurfaceHover)
			}
			chip.Children(func() {
				ui.Text(c, a.text.BackgroundTasks(len(jobs))).FontSize(12).TextColor(t.TextMuted)
			})
			if chip.Clicked() {
				a.view.jobsOpen = !a.view.jobsOpen
			}
			if !a.view.jobsOpen {
				return
			}
			a.backgroundPanel(c, chip, jobs)
		})
}

// backgroundPanel lists the running commands above the chip and closes on a press outside or Escape.
func (a *App) backgroundPanel(c *ui.Context, chip ui.Element, jobs []job.Record) {
	t := c.Theme()
	ui.Overlay(c, func() {
		panel := ui.Column(c).
			AttachTo(chip, ui.AnchorTopStart, ui.AnchorBottomStart).
			Margin(0, 0, 6, 0).
			Width(320).
			Padding(4).
			Radius(10).
			Background(t.Background).
			Border(1, t.Border).
			Shadow(0, 8, 24, 0, ui.RGBA(0, 0, 0, 0.18)).
			Role(ui.RolePopup).
			Label(a.text.BackgroundTasks(len(jobs)))
		panel.Children(func() {
			ui.Scroll(c).FillWidth().MaxHeight(228).Children(func() {
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					for _, record := range jobs {
						a.backgroundRow(c, record)
					}
				})
			})
		})
		if panel.PressedOutside() || panel.OverlayShortcut(0, ui.KeyEscape) {
			a.view.jobsOpen = false
		}
	})
}

// backgroundRow draws one command with its state and a stop control.
func (a *App) backgroundRow(c *ui.Context, record job.Record) {
	t := c.Theme()
	ui.Row(c).
		FillWidth().
		AlignItems(ui.Center).
		Padding(6, 8).
		Gap(8).
		Radius(6).
		Children(func() {
			ui.Text(c, record.Command).
				Font("monospace").
				FontSize(12).
				TextColor(t.Text).
				MaxLines(1).
				Grow(1)
			if record.Stopping {
				ui.Text(c, a.text.BackgroundStopping()).
					FontSize(10).
					TextColor(t.TextMuted).
					Shrink(0)
				return
			}
			stop := ui.ButtonBase(c).
				Size(18, 18).
				Radius(4).
				Label(a.text.BackgroundStop())
			if stop.Hovered() {
				stop.Background(t.Text.Alpha(0.08))
			}
			stop.Children(func() {
				ui.Text(c, "×").FontSize(13).TextColor(t.TextMuted)
			})
			if stop.Clicked() {
				a.stopBackground(record.ID)
			}
		})
}

// stopBackground asks a running command to stop and redraws its row.
func (a *App) stopBackground(id string) {
	if a.jobs == nil {
		return
	}
	a.jobs.Stop(id, a.text.BackgroundUserStopped())
	if a.Win != nil {
		a.Win.Invalidate()
	}
}

// noticeLine draws a background result as one quiet line, which reveals the call that started it.
func (a *App) noticeLine(c *ui.Context, conv *agent.Conversation, m *agent.Message, part *agent.Part) {
	t := c.Theme()
	key := fmt.Sprintf("%d:notice:%d", conv.ID, m.ID)
	open := a.view.openPart(key)
	color := t.Text
	switch part.Outcome {
	case agent.NoticeFailed:
		color = t.Danger
	case agent.NoticeStopped:
		color = t.Warning
	}
	clickable := part.ToolCallID != "" || part.Output != ""
	ui.Column(c).FillWidth().MaxWidth(760).AlignSelf(ui.Center).Children(func() {
		row := ui.Row(c).
			FillWidth().
			MinHeight(28).
			Padding(0, 6).
			AlignItems(ui.Center).
			Gap(8).
			Radius(6)
		if clickable {
			row.Cursor(ui.CursorPointer).Role(ui.RoleButton).Label(part.Text + " " + part.Input)
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			row.OnClick(func() {
				if a.revealCall(conv, part.ToolCallID) {
					return
				}
				*open = !*open
				if a.Win != nil {
					a.Win.Invalidate()
				}
			})
		}
		row.Children(func() {
			ui.Box(c).Size(6, 6).Radius(3).Background(color).Shrink(0)
			ui.Text(c, part.Text).FontSize(12).FontWeight(530).TextColor(color).Shrink(0)
			ui.Text(c, "·").FontSize(12).TextColor(t.TextMuted).Shrink(0)
			ui.Text(c, part.Input).
				Font("monospace").
				FontSize(11).
				TextColor(t.TextMuted).
				MaxLines(1).
				Grow(1)
		})
		if *open && part.ToolCallID == "" {
			a.noticeOutput(c, part)
		}
	})
}

// noticeOutput shows a notice's output when its call is no longer in the timeline.
func (a *App) noticeOutput(c *ui.Context, part *agent.Part) {
	t := c.Theme()
	output := part.Output
	if output == "" && part.OutputPath != "" {
		output = job.Preview(part.OutputPath)
	}
	ui.Column(c).FillWidth().Padding(0, 6).Children(func() {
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
						FontSize(11).
						TextColor(t.TextMuted).
						MaxLines(10).
						Selectable()
				}
				if part.OutputPath != "" {
					ui.Text(c, a.text.ToolOutputSaved(part.OutputPath)).
						FontSize(10).
						TextColor(t.TextMuted).
						MaxLines(2).
						Selectable()
				}
			})
	})
}

// revealCall opens the call that started background work and scrolls to it.
func (a *App) revealCall(conv *agent.Conversation, callID string) bool {
	if callID == "" {
		return false
	}
	for i, row := range a.rowsFor(conv) {
		if row.kind != chatRowActivity {
			continue
		}
		for _, ref := range row.parts {
			if ref.part.Type != agent.PartTool || ref.part.ToolCallID != callID {
				continue
			}
			*a.view.openPart(fmt.Sprintf("%d:g%d:%d", conv.ID, row.parts[0].message.ID, row.parts[0].index)) = true
			*a.view.openPart(fmt.Sprintf("%d:%d:%d", conv.ID, ref.message.ID, ref.index)) = true
			if list := a.view.lists[conv.ID]; list != nil {
				list.ScrollTo(i, ui.Start)
			}
			if a.Win != nil {
				a.Win.Invalidate()
			}
			return true
		}
	}
	return false
}
