package views

import (
	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// BackgroundProps is the running commands' chip and panel state.
type BackgroundProps struct {
	Open   *ui.Signal[bool]
	Text   locales.Messages
	Jobs   func() []viewmodel.BackgroundJob
	OnStop func(string)
}

// BackgroundTasks floats one pill naming the running commands, with a panel that stops them.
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
							s.Background(components.PanelColor()), components.Floating(),
						).
						Role(ui.RolePopup).
						Label(props.Text.BackgroundTasks(len(props.Jobs())))
					panel.Children(func() {
						ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(228)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
								ui.For(props.Jobs, func(job viewmodel.BackgroundJob) string { return job.ID }, func(job viewmodel.BackgroundJob) {
									backgroundRow(props, job)
								})
							})
						})
					})
				})
				label := props.Text.BackgroundTasks(len(props.Jobs()))
				chip := ui.ButtonBase().
					Style(
						s.Height(32), s.Padding(0, 10), s.Gap(6), s.Radius(8), s.Align(s.Center),
						s.Background(components.PanelColor()), components.Raised(),
						s.Hover(s.Background(components.OverlayHover())),
					).
					Label(label)
				chip.OnClick(func() { props.Open.Set(!props.Open.Peek()) })
				chip.Children(func() {
					components.SmallIcon("terminal").Style(s.TextColor(s.Palette.TextMuted))
					ui.Text(func() string { return props.Text.BackgroundTasks(len(props.Jobs())) }).
						Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted))
				})
			})
		},
	)
}

// backgroundRow draws one command with its state and a stop control.
func backgroundRow(props BackgroundProps, job viewmodel.BackgroundJob) {
	ui.Row().
		Style(
			s.Width(s.Fill), s.Align(s.Center), s.Padding(6, 8), s.Gap(8), s.Radius(6),
			s.Hover(s.Background(components.OverlayHover())),
		).
		Children(func() {
			ui.Text(job.Command).
				Style(s.Font("monospace"), s.FontSize(13), s.TextColor(s.Palette.Text), s.MaxLines(1), s.Grow(1))
			if job.Stopping {
				ui.Text(props.Text.BackgroundStopping()).
					Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
				return
			}
			components.IconButton(components.IconButtonProps{
				Icon:  "x",
				Label: props.Text.BackgroundStop(),
				Size:  20,
				OnClick: func() {
					if props.OnStop != nil {
						props.OnStop(job.ID)
					}
				},
			})
		})
}
