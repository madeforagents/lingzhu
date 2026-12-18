package views

import (
	"strconv"

	"lingzhu/internal/ui/components"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// queuedPrompts lists the prompts waiting for the reply to end, above the composer.
func queuedPrompts(host ChatHost, convID uint64) {
	rev := host.MetaRevision()
	ui.Show(
		func() bool {
			rev.Get()
			return len(host.Queued(convID)) > 0
		},
		func() {
			text := host.Text()
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 0, 6, 0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.MaxWidth(chatDockWidth), s.AlignSelf(s.Center)).Children(func() {
					panel := ui.Column().
						Style(
							s.Width(s.Fill), s.Padding(8), s.Gap(6), s.Radius(10),
							s.Background(components.PanelColor()), components.Raised(),
						)
					panel.Children(func() {
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Box().
								Style(
									s.Width(6), s.Height(6), s.Radius(3),
									s.Background(func() s.Color {
										rev.Get()
										if host.QueuePaused(convID) {
											return s.Palette.Warning
										}
										return s.Palette.Success
									}),
								).
								AccessHidden(true)
							ui.Text(func() string {
								rev.Get()
								title := text.QueueTitle(len(host.Queued(convID)))
								if host.QueuePaused(convID) {
									title = text.QueuePaused() + " · " + title
								}
								return title
							}).Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.TextMuted), s.Grow(1))
							ui.Show(
								func() bool { rev.Get(); return host.CanUndoQueued(convID) },
								func() {
									undo := ui.ButtonBase().
										Style(
											s.Height(24), s.Padding(0, 8), s.Radius(6),
											s.Hover(s.Background(components.OverlayHover())),
										).
										Label(text.QueueUndo())
									undo.OnClick(func() { host.UndoQueued(convID) })
									undo.Children(func() {
										ui.Text(text.QueueUndo()).Style(s.FontSize(13), s.TextColor(s.Palette.Text))
									})
								},
							)
							ui.Show(
								func() bool { rev.Get(); return host.QueuePaused(convID) && !host.Busy(convID) },
								func() {
									send := ui.ButtonBase().
										Style(
											s.Height(24), s.Padding(0, 8), s.Radius(6),
											s.Hover(s.Background(components.OverlayHover())),
										).
										Label(text.QueueSend())
									send.OnClick(func() { host.SendQueued(convID) })
									send.Children(func() {
										ui.Text(text.QueueSend()).Style(s.FontSize(13), s.TextColor(s.Palette.Text))
									})
								},
							)
						})
						ui.ScrollView().Style(s.Width(s.Fill), s.MaxHeight(148)).Children(func() {
							ui.For(
								func() []queuedPrompt {
									rev.Get()
									queued := host.Queued(convID)
									out := make([]queuedPrompt, len(queued))
									for i, text := range queued {
										out[i] = queuedPrompt{Index: i, Text: text, Total: len(queued)}
									}
									return out
								},
								func(prompt queuedPrompt) queuedPrompt { return prompt },
								func(prompt queuedPrompt) {
									queuedPromptRow(host, convID, prompt)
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
	Total int
}

// queuedPromptRow draws one queued prompt with its position and actions.
func queuedPromptRow(host ChatHost, convID uint64, prompt queuedPrompt) {
	text := host.Text()
	queued, index := prompt.Text, prompt.Index
	ui.Row().
		Style(
			s.Width(s.Fill), s.Align(s.Center), s.Padding(6, 8), s.Gap(8), s.Radius(6),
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
			ui.Text(queued).Style(s.FontSize(13), s.TextColor(s.Palette.Text), s.MaxLines(2), s.Grow(1))
			if index > 0 {
				components.IconButton(components.IconButtonProps{
					Icon:    "chevron-up",
					Label:   text.QueueMoveUp(),
					Size:    24,
					OnClick: func() { host.MoveQueued(convID, index, -1) },
				})
			}
			if index+1 < prompt.Total {
				components.IconButton(components.IconButtonProps{
					Icon:    "chevron-down",
					Label:   text.QueueMoveDown(),
					Size:    24,
					OnClick: func() { host.MoveQueued(convID, index, 1) },
				})
			}
			steer := ui.ButtonBase().
				Style(
					s.Height(24), s.Padding(0, 8), s.Radius(6),
					s.Hover(s.Background(components.OverlayHover())),
				).
				Label(text.QueueSendNow()).
				Tooltip(text.QueueSteerHint())
			steer.OnClick(func() { host.SteerQueued(convID, index) })
			steer.Children(func() {
				ui.Text(text.QueueSendNow()).Style(s.FontSize(13), s.TextColor(s.Palette.Text))
			})
			components.IconButton(components.IconButtonProps{
				Icon:    "pencil",
				Label:   text.QueueEdit(),
				Size:    24,
				OnClick: func() { host.EditQueued(convID, index) },
			})
			components.IconButton(components.IconButtonProps{
				Icon:    "x",
				Label:   text.QueueRemove(),
				Size:    24,
				OnClick: func() { host.RemoveQueued(convID, index) },
			})
		})
}
