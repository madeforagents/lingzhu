// Package components holds the app's reusable interface pieces, drawn from the theme with no app state.
package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// The backgrounds the app's light and dark themes use.
)

const (
	lightBackground = "#fcfcfc"
	darkBackground  = "#161616"
)

// WindowBackground colors the window before its first frame, in the colors Theme paints the light and dark backgrounds, so it does not flash white as the app starts.
const WindowBackground = "light-dark(" + lightBackground + ", " + darkBackground + ")"

// Theme is the app's look: warm neutral surfaces, hairline borders and compact spacing, on the system's light or dark appearance.
func Theme(base *ui.Theme) *ui.Theme {
	accent := s.Hex("#3f6cd4")
	if base.Dark {
		accent = s.Hex("#7aa2f7")
	}
	t := base.WithAccent(accent)
	if t.Dark {
		t.Background = s.Hex(darkBackground)
		t.Surface = s.Hex("#232323")
		t.SurfaceHover = s.Hex("#2b2b2b")
		t.SurfacePressed = s.Hex("#343434")
		t.Border = s.RGBA(255, 255, 255, 0.12)
		t.Text = s.Hex("#ededed")
		t.TextMuted = s.Hex("#a0a0a0")
		t.Danger = s.Hex("#f87171")
	} else {
		t.Background = s.Hex(lightBackground)
		t.Surface = s.Hex("#f3f3f3")
		t.SurfaceHover = s.Hex("#ececec")
		t.SurfacePressed = s.Hex("#e2e2e2")
		t.Border = s.RGBA(0, 0, 0, 0.12)
		t.Text = s.Hex("#171717")
		t.TextMuted = s.Hex("#6f6f6f")
		t.Danger = s.Hex("#b42318")
	}
	t.Radius = 8
	t.Spacing = 3
	return t
}
