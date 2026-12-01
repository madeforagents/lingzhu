package app

import (
	"lingzhu/internal/agent"

	"github.com/egoist/mygo/ui"
)

// backgroundTasks lists the conversation's running commands above the composer, each with a stop control.
func (a *App) backgroundTasks(c *ui.Context, conv *agent.Conversation) {
	if a.jobs == nil {
		return
	}
	jobs := a.jobs.Running(conv.ID)
	if len(jobs) == 0 {
		return
	}
	t := c.Theme()
	ui.Column(c).
		FillWidth().
		MaxWidth(840).
		AlignSelf(ui.Center).
		Padding(0, 20, 4, 20).
		Gap(4).
		Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, a.text.BackgroundTasks(len(jobs))).FontSize(11).TextColor(t.TextMuted).Grow(1)
			})
			ui.Scroll(c).FillWidth().MaxHeight(132).Children(func() {
				ui.Column(c).FillWidth().Gap(4).Children(func() {
					for _, record := range jobs {
						job := record
						row := ui.Row(c).
							FillWidth().
							AlignItems(ui.Center).
							Padding(4, 8).
							Gap(8).
							Radius(6).
							Background(t.Surface)
						row.Children(func() {
							ui.Text(c, job.Command).
								Font("monospace").
								FontSize(11).
								TextColor(t.Text).
								MaxLines(1).
								Grow(1)
							if job.Stopping {
								ui.Text(c, a.text.BackgroundStopping()).
									FontSize(10).
									TextColor(t.TextMuted).
									Shrink(0)
								return
							}
							ui.Text(c, a.text.BackgroundRunning()).
								FontSize(10).
								TextColor(t.TextMuted).
								Shrink(0)
							stop := ui.ButtonBase(c).
								Height(18).
								Padding(0, 5).
								Radius(4).
								Label(a.text.BackgroundStop())
							if stop.Hovered() {
								stop.Background(t.Text.Alpha(0.08))
							}
							stop.Children(func() {
								ui.Text(c, a.text.BackgroundStop()).FontSize(10).TextColor(t.TextMuted)
							})
							if stop.Clicked() {
								a.stopBackground(job.ID)
							}
						})
					}
				})
			})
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
