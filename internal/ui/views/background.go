package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/workspace/job"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// BackgroundProps is the running commands' chip and panel state.
type BackgroundProps struct {
	Open   *ui.Signal[bool]
	Text   locales.Messages
	Jobs   func() []job.Record
	OnStop func(string)
}

// BackgroundTasks floats one chip naming the running commands, with a panel that stops them.
func BackgroundTasks(props BackgroundProps) {
	ui.Show(
		func() bool { return len(props.Jobs()) > 0 },
		func() {
			ui.Column().Style(s.Width(s.Fill), s.NoShrink(true)).Children(func() {
				ui.Show(props.Open, func() {
					panel := ui.Column().
						Style(
							s.Width(s.Fill), s.MaxWidth(320), s.AlignSelf(s.Center),
							s.Padding(4), s.Gap(2), s.Radius(10),
							s.Background(s.Palette.Background),
							s.BorderWidth(1), s.BorderColor(s.Palette.Border),
							s.Shadow(s.BoxShadow{X: 0, Y: 8, Blur: 24, Color: s.RGBA(0, 0, 0, 0.18)}),
						).
						Role(ui.RolePopup).
						Label(props.Text.BackgroundTasks(len(props.Jobs())))
					panel.Children(func() {
						ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(228)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
								ui.For(props.Jobs, func(record job.Record) string { return record.ID }, func(record job.Record) {
									backgroundRow(props, record)
								})
							})
						})
					})
				})
				label := props.Text.BackgroundTasks(len(props.Jobs()))
				chip := ui.ButtonBase().
					Style(
						s.Height(28), s.Padding(0, 12), s.Radius(8),
						s.Background(s.Palette.Surface),
						s.BorderWidth(1), s.BorderColor(s.Palette.Border),
						s.Hover(s.Background(s.Palette.SurfaceHover)),
					).
					Label(label)
				chip.OnClick(func() { props.Open.Set(!props.Open.Peek()) })
				chip.Children(func() {
					ui.Text(func() string { return props.Text.BackgroundTasks(len(props.Jobs())) }).
						Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
				})
			})
		},
	)
}

// backgroundRow draws one command with its state and a stop control.
func backgroundRow(props BackgroundProps, record job.Record) {
	ui.Row().
		Style(s.Width(s.Fill), s.Align(s.Center), s.Padding(6, 8), s.Gap(8), s.Radius(6)).
		Children(func() {
			ui.Text(record.Command).
				Style(s.Font("monospace"), s.FontSize(12), s.TextColor(s.Palette.Text), s.MaxLines(1), s.Grow(1))
			if record.Stopping {
				ui.Text(props.Text.BackgroundStopping()).
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				return
			}
			stop := ui.ButtonBase().
				Style(
					s.Width(18), s.Height(18), s.Radius(6),
					s.Hover(s.Background(s.Palette.Text.Alpha(0.08))),
				).
				Label(props.Text.BackgroundStop())
			stop.OnClick(func() {
				if props.OnStop != nil {
					props.OnStop(record.ID)
				}
			})
			stop.Children(func() {
				ui.Text("×").Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
			})
		})
}
