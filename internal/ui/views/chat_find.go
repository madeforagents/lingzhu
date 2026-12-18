package views

import (
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// findBar draws the in-chat find bar and moves the list to the active prose match.
func findBar(host ChatHost, rows func() []viewmodel.Row, list func() *ui.ListElement[viewmodel.Row, any]) {
	open, query, index := host.FindOpen(), host.FindQuery(), host.FindIndex()
	matches := func() []viewmodel.FindMatch {
		return viewmodel.FindMatches(rows(), query.Peek())
	}
	scroll := func(match viewmodel.FindMatch) {
		if l := list(); l != nil && l.Valid() {
			l.ScrollTo(match.Row, s.Center)
		}
	}
	step := func(delta int) {
		found := matches()
		if len(found) == 0 {
			return
		}
		current := index.Peek()
		if current < 0 || current >= len(found) {
			current = 0
			index.Set(0)
		}
		if delta != 0 {
			current = (current + delta + len(found)) % len(found)
			index.Set(current)
		}
		scroll(found[current])
	}
	ui.Watch(query.Get, func(_, _ string) {
		index.Set(0)
		step(0)
	})
	ui.Watch(index.Get, func(_, _ int) {
		found := matches()
		if current := index.Peek(); current >= 0 && current < len(found) {
			scroll(found[current])
		}
	})
	ui.Show(open.Get, func() {
		text := host.Text()
		ui.Column().
			Style(
				s.Width(s.Fill), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0),
			).
			Children(func() {
				ui.Column().
					Style(s.Width(s.Fill), s.MaxWidth(chatDockWidth), s.AlignSelf(s.Center)).
					Children(func() {
						components.FindBar(components.FindBarProps{
							Text:          query,
							Placeholder:   text.FindInChat(),
							Label:         text.FindInChat(),
							CloseLabel:    text.CloseSearch(),
							PreviousLabel: text.FindPrevious(),
							NextLabel:     text.FindNext(),
							Status: func() string {
								host.ContentRevision().Get()
								text := host.Text()
								if query.Get() == "" {
									return ""
								}
								found := viewmodel.FindMatches(rows(), query.Get())
								if len(found) == 0 {
									return text.FindNoMatches()
								}
								current := min(max(index.Get(), 0), len(found)-1)
								return text.FindCount(current+1, len(found))
							},
							OnKey: func(k ui.TextKey) bool {
								switch k.Key {
								case ui.KeyEnter:
									if k.Mods&ui.Shift != 0 {
										step(-1)
									} else {
										step(1)
									}
									return true
								case ui.KeyUp:
									step(-1)
									return true
								case ui.KeyDown:
									step(1)
									return true
								}
								return false
							},
							OnPrevious: func() { step(-1) },
							OnNext:     func() { step(1) },
							OnClose:    func() { open.Set(false) },
						})
					})
			})
	})
}
