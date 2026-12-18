package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// FindBarProps is a find bar: the query it edits, its labels, the match status text, and its actions.
type FindBarProps struct {
	Text          *ui.Signal[string]
	Placeholder   string
	Label         string
	CloseLabel    string
	PreviousLabel string
	NextLabel     string
	Status        func() string
	OnKey         func(ui.TextKey) bool
	OnPrevious    func()
	OnNext        func()
	OnClose       func()
}

// FindBar draws a quiet bar for finding text in a view: a field, match count, step buttons and close.
func FindBar(p FindBarProps) {
	ui.Row().
		Style(s.Width(s.Fill), s.Height(40), s.Padding(0, 10), s.Gap(6), s.Align(s.Center)).
		Children(func() {
			Icon("search").Style(s.TextColor(s.Palette.TextMuted))
			in := ui.TextInputBase(p.Text).Placeholder(p.Placeholder)
			in.Label(p.Label)
			in.AutoFocus()
			in.FocusRing(false)
			in.OnTextKey(func(k ui.TextKey) bool {
				if p.OnKey != nil && p.OnKey(k) {
					return true
				}
				if k.Key != ui.KeyEscape {
					return false
				}
				if p.OnClose != nil {
					p.OnClose()
				}
				return true
			})
			in.Style(
				s.Grow(1), s.MinHeight(0), s.Height(28), s.Padding(0, 4), s.FontSize(13),
				s.Background(s.Transparent),
				s.PlaceholderColor(s.Palette.Text.Alpha(0.45)),
			)
			if p.Status != nil {
				ui.Text(p.Status).
					Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoWrap(true), s.NoShrink(true)).
					Role(ui.RoleStatus)
			}
			for _, step := range []struct {
				icon, label string
				fn          func()
			}{
				{"chevron-up", p.PreviousLabel, p.OnPrevious},
				{"chevron-down", p.NextLabel, p.OnNext},
			} {
				IconButton(IconButtonProps{
					Icon:    step.icon,
					Label:   step.label,
					Size:    24,
					OnClick: step.fn,
				})
			}
			IconButton(IconButtonProps{
				Icon:    "x",
				Label:   p.CloseLabel,
				Size:    24,
				OnClick: p.OnClose,
			})
		})
}
