package views

import (
	"strconv"

	"lingzhu/internal/assistant/agent"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// queuedPrompts lists the prompts waiting for the reply to end, above the composer.
func queuedPrompts(host ChatHost, conv *agent.Conversation) {
	rev := host.Revision()
	ui.Show(
		func() bool {
			rev.Get()
			return len(conv.Queued) > 0
		},
		func() {
			text := host.Text()
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 0, 6, 0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(chatDockWidth), s.AlignSelf(s.Center)).Children(func() {
					panel := ui.Column().
						Style(
							s.Width(s.Fill), s.Padding(8), s.Gap(6), s.Radius(10),
							s.Background(s.Palette.Background),
							s.BorderWidth(1), s.BorderColor(s.Palette.Border),
							s.Shadow(s.BoxShadow{X: 0, Y: 4, Blur: 18, Color: s.RGBA(0, 0, 0, 0.12)}),
						)
					panel.Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Box().
								Style(
									s.Width(6), s.Height(6), s.Radius(3),
									s.Background(func() s.Color {
										rev.Get()
										if host.QueuePaused(conv) {
											return s.Palette.Warning
										}
										return s.Palette.Success
									}),
								).
								AccessHidden(true)
							ui.Text(func() string {
								rev.Get()
								title := text.QueueTitle(len(conv.Queued))
								if host.QueuePaused(conv) {
									title = text.QueuePaused() + " · " + title
								}
								return title
							}).Style(s.FontSize(12), s.FontWeight(500), s.TextColor(s.Palette.TextMuted), s.Grow(1))
							ui.Show(
								func() bool { rev.Get(); return host.QueuePaused(conv) && !conv.Busy() },
								func() {
									send := ui.ButtonBase().
										Style(
											s.Height(24), s.Padding(0, 8), s.Radius(6), s.Background(s.Palette.Surface),
											s.Hover(s.Background(s.Palette.SurfaceHover)),
										).
										Label(text.QueueSend())
									send.OnClick(func() { host.SendQueued(conv) })
									send.Children(func() {
										ui.Text(text.QueueSend()).Style(s.FontSize(11), s.TextColor(s.Palette.Text))
									})
								},
							)
						})
						ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(148)).Children(func() {
							ui.For(
								func() []queuedPrompt {
									rev.Get()
									out := make([]queuedPrompt, len(conv.Queued))
									for i, text := range conv.Queued {
										out[i] = queuedPrompt{Index: i, Text: text}
									}
									return out
								},
								func(prompt queuedPrompt) int { return prompt.Index },
								func(prompt queuedPrompt) {
									queuedPromptRow(host, conv, prompt.Text, prompt.Index)
								},
							)
						})
					})
				})
			})
		},
	)
}

// queuedPrompt is one waiting prompt and its place.
type queuedPrompt struct {
	Index int
	Text  string
}

// queuedPromptRow draws one queued prompt with its position and actions.
func queuedPromptRow(host ChatHost, conv *agent.Conversation, queued string, index int) {
	text := host.Text()
	ui.Row().
		Style(
			s.Width(s.Fill), s.Align(s.Center), s.Padding(6, 8), s.Gap(8), s.Radius(7),
			s.Background(s.Palette.Surface), s.Hover(s.Background(s.Palette.SurfaceHover)),
		).
		Children(func() {
			ui.Box().
				Style(
					s.Width(20), s.Height(20), s.Radius(6), s.Background(s.Palette.Text.Alpha(0.06)),
					s.Align(s.Center), s.Justify(s.Center),
				).
				AccessHidden(true).
				Children(func() {
					ui.Text(strconv.Itoa(index+1)).Style(s.FontSize(10), s.FontWeight(600), s.TextColor(s.Palette.TextMuted))
				})
			ui.Text(queued).Style(s.FontSize(12), s.TextColor(s.Palette.Text), s.MaxLines(2), s.Grow(1))
			steer := ui.ButtonBase().
				Style(
					s.Height(24), s.Padding(0, 8), s.Radius(6),
					s.Hover(s.Background(s.Palette.Text.Alpha(0.08))),
				).
				Label(text.QueueSendNow()).
				Tooltip(text.QueueSteerHint())
			steer.OnClick(func() { host.SteerQueued(conv, index) })
			steer.Children(func() {
				ui.Text(text.QueueSendNow()).Style(s.FontSize(11), s.FontWeight(500), s.TextColor(s.Palette.Text))
			})
			remove := ui.ButtonBase().
				Style(
					s.Width(24), s.Height(24), s.Radius(6),
					s.Hover(s.Background(s.Palette.Danger.Alpha(0.10))),
				).
				Label(text.QueueRemove()).
				Tooltip(text.QueueRemove())
			remove.OnClick(func() { host.RemoveQueued(conv, index) })
			remove.Children(func() {
				ui.Text("×").Style(s.FontSize(14), s.TextColor(s.Palette.TextMuted))
			})
		})
}
