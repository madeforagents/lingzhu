package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CopyProps is a quiet control that copies text, and says so with a check for a moment.
type CopyProps struct {
	// Label names the control for assistive technology; Done replaces it just after copying.
	Label  string
	Done   string
	Copied func() bool
	Text   func() string
	OnCopy func(text string)
}

// CopyButton draws the clipboard glyph, or a check while Copied, in a fixed 20 DIP box so copying never moves what is around it.
func CopyButton(p CopyProps) {
	ui.Dynamic(func() {
		copied := p.Copied != nil && p.Copied()
		label := p.Label
		if copied {
			label = p.Done
		}
		ink := s.Palette.TextMuted
		if copied {
			ink = s.Palette.Success
		}
		button := ui.ButtonBase().
			Style(
				s.Width(20), s.Height(20), s.Radius(4), s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(OverlayHover())),
				s.Pressed(s.Background(OverlayPressed())),
			).
			Label(label)
		button.OnClick(func() {
			if p.OnCopy != nil {
				text := ""
				if p.Text != nil {
					text = p.Text()
				}
				p.OnCopy(text)
			}
		})
		button.Children(func() {
			name := "copy"
			if copied {
				name = "check"
			}
			SmallIcon(name).Style(s.TextColor(ink))
		})
	})
}
