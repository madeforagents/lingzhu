package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type BadgeTone uint8

const (
	BadgeNeutral BadgeTone = iota
	BadgeDanger
	BadgeWarning
	BadgeSuccess
)

// BadgeProps is a short state label shown beside a row.
type BadgeProps struct {
	Label string
	Tone  BadgeTone
}

// Badge draws a state as a small tag on the theme's surface, in the tone's color.
func Badge(p BadgeProps) {
	ink := s.Palette.TextMuted
	switch p.Tone {
	case BadgeDanger:
		ink = s.Palette.Danger
	case BadgeWarning:
		ink = s.Palette.Warning
	case BadgeSuccess:
		ink = s.Palette.Success
	}
	ui.Row().
		Style(
			s.Height(16), s.Padding(0, 5), s.Radius(4), s.NoShrink(true), s.Align(s.Center),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		).
		Children(func() {
			ui.Text(p.Label).
				ContentTransition(ui.ContentTransition{Morph: true}).
				Style(s.FontSize(11), s.FontWeight(530), s.TextColor(ink), s.MaxLines(1))
		})
}
