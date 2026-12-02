package components

import "github.com/egoist/mygo/ui"

// BadgeTone colors a badge by the state it reports.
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
func Badge(c *ui.Context, p BadgeProps) {
	t := c.Theme()
	ink := t.TextMuted
	switch p.Tone {
	case BadgeDanger:
		ink = t.Danger
	case BadgeWarning:
		ink = t.Warning
	case BadgeSuccess:
		ink = t.Success
	}
	ui.Row(c).
		Height(20).
		Padding(0, 6).
		Radius(6).
		Shrink(0).
		AlignItems(ui.Center).
		Background(t.Surface).
		Children(func() {
			ui.Text(c, p.Label).FontSize(11).TextColor(ink).MaxLines(1)
		})
}
