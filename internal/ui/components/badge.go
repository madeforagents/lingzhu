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

// TagProps is a whisper-tint micro badge shown at the end of a row's words.
type TagProps struct {
	Label  string
	Danger bool
}

// Tag draws a borderless 20pt tag, muted by default or in the danger colors.
func Tag(p TagProps) {
	fill, ink := s.Palette.Text.Alpha(0.06), s.Palette.TextMuted
	if p.Danger {
		fill, ink = s.Palette.Danger.Alpha(0.12), s.Palette.Danger
	}
	ui.Row().
		Style(
			s.Height(20), s.Padding(0, 5), s.Radius(4), s.NoShrink(true), s.Align(s.Center),
			s.Background(fill),
		).
		Children(func() {
			ui.Text(p.Label).
				ContentTransition(ui.ContentTransition{Morph: true}).
				Style(s.FontSize(11), s.FontWeight(530), s.LineHeight(1.45), s.TextColor(ink), s.MaxLines(1))
		})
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
