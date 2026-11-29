// Package components holds the app's reusable interface pieces: window
// chrome, buttons, chips and the composer. They draw from the theme and
// report what the user did, and know nothing of conversations or settings.
package components

import "github.com/egoist/mygo/ui"

// The backgrounds the app's light and dark themes use.
const (
	lightBackground = "#fcfcfc"
	darkBackground  = "#161616"
)

// WindowBackground colors the window before its first frame, in the colors
// Theme paints the light and dark backgrounds, so it does not flash white
// as the app starts.
const WindowBackground = "light-dark(" + lightBackground + ", " + darkBackground + ")"

// Theme is the app's look: warm neutral surfaces, hairline borders and
// compact spacing, on the system's light or dark appearance.
func Theme(base *ui.Theme) *ui.Theme {
	accent := ui.Hex("#3f6cd4")
	if base.Dark {
		accent = ui.Hex("#7aa2f7")
	}
	t := base.WithAccent(accent)
	if t.Dark {
		t.Background = ui.Hex(darkBackground)
		t.Surface = ui.Hex("#232323")
		t.SurfaceHover = ui.Hex("#2b2b2b")
		t.SurfacePressed = ui.Hex("#343434")
		t.Border = ui.RGBA(255, 255, 255, 0.12)
		t.Text = ui.Hex("#ededed")
		t.TextMuted = ui.Hex("#a0a0a0")
		t.Danger = ui.Hex("#f87171")
	} else {
		t.Background = ui.Hex(lightBackground)
		t.Surface = ui.Hex("#f3f3f3")
		t.SurfaceHover = ui.Hex("#ececec")
		t.SurfacePressed = ui.Hex("#e2e2e2")
		t.Border = ui.RGBA(0, 0, 0, 0.12)
		t.Text = ui.Hex("#171717")
		t.TextMuted = ui.Hex("#6f6f6f")
		t.Danger = ui.Hex("#b42318")
	}
	t.Radius = 8
	t.Spacing = 3
	return t
}
