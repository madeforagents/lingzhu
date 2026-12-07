package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// BadgeTone colors a badge by the state it reports.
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

// Badge draws a state as a quiet capsule on the theme's surface, in the tone's color.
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
		Style(s.Height(20), s.Padding(0, 6), s.Radius(6), s.NoShrink(true), s.Align(s.Center), s.Background(s.Palette.
			Surface)).
		Children(func() {
			ui.Text(p.Label).Style(s.FontSize(11), s.TextColor(ink), s.MaxLines(1))
		})
}
