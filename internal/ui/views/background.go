package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/workspace/job"

	"github.com/egoist/mygo/ui"
)

// BackgroundState is the chip's open state and the conversation it belongs to.
type BackgroundState struct {
	conv uint64
	open bool
}

// BackgroundProps is the running commands' chip and panel state.
type BackgroundProps struct {
	Open   *bool
	Text   locales.Messages
	Jobs   []job.Record
	OnStop func(string)
}

// BackgroundTasks floats one chip naming the running commands, with a panel that stops them.
func BackgroundTasks(c *ui.Context, props BackgroundProps) {
	t := c.Theme()
	ui.Row(c).FillWidth().Shrink(0).Children(func() {
		label := props.Text.BackgroundTasks(len(props.Jobs))
		chip := ui.ButtonBase(c).
			Height(28).
			Padding(0, 12).
			Radius(8).
			Label(label).
			Background(t.Surface).
			Border(1, t.Border)
		if chip.Hovered() || *props.Open {
			chip.Background(t.SurfaceHover)
		}
		chip.Children(func() {
			ui.Text(c, label).FontSize(12).TextColor(t.TextMuted)
		})
		if chip.Clicked() {
			*props.Open = !*props.Open
		}
		if !*props.Open {
			return
		}
		backgroundPanel(c, props, chip)
	})
}

// backgroundPanel lists the running commands above the chip and closes on a press outside or Escape.
func backgroundPanel(c *ui.Context, props BackgroundProps, chip ui.Element) {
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
			Label(props.Text.BackgroundTasks(len(props.Jobs)))
		panel.Children(func() {
			ui.Scroll(c).FillWidth().MaxHeight(228).Children(func() {
				ui.Column(c).FillWidth().Gap(2).Children(func() {
					for _, record := range props.Jobs {
						backgroundRow(c, props, record)
					}
				})
			})
		})
		if panel.PressedOutside() || panel.OverlayShortcut(0, ui.KeyEscape) {
			*props.Open = false
		}
	})
}

// backgroundRow draws one command with its state and a stop control.
func backgroundRow(c *ui.Context, props BackgroundProps, record job.Record) {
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
				ui.Text(c, props.Text.BackgroundStopping()).
					FontSize(11).
					TextColor(t.TextMuted).
					Shrink(0)
				return
			}
			stop := ui.ButtonBase(c).
				Size(18, 18).
				Radius(6).
				Label(props.Text.BackgroundStop())
			if stop.Hovered() {
				stop.Background(t.Text.Alpha(0.08))
			}
			stop.Children(func() {
				ui.Text(c, "×").FontSize(12).TextColor(t.TextMuted)
			})
			if stop.Clicked() && props.OnStop != nil {
				props.OnStop(record.ID)
			}
		})
}
