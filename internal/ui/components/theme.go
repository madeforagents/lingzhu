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

// ThemeVariant is Theme under a named palette: the default warm neutrals, a cool slate, or a paper sepia. Unknown names keep the default.
func ThemeVariant(base *ui.Theme, variant string) *ui.Theme {
	t := Theme(base)
	switch variant {
	case "slate":
		if t.Dark {
			t = t.WithAccent(s.Hex("#60a5fa"))
			t.Background = s.Hex("#0b1220")
			t.Surface = s.Hex("#16202f")
			t.SurfaceHover = s.Hex("#1d2a3d")
			t.SurfacePressed = s.Hex("#26374d")
			t.Border = s.RGBA(148, 163, 184, 0.16)
			t.Text = s.Hex("#e2e8f0")
			t.TextMuted = s.Hex("#94a3b8")
		} else {
			t = t.WithAccent(s.Hex("#2563eb"))
			t.Background = s.Hex("#f8fafc")
			t.Surface = s.Hex("#eef2f6")
			t.SurfaceHover = s.Hex("#e2e8f0")
			t.SurfacePressed = s.Hex("#d5dee9")
			t.Border = s.RGBA(100, 116, 139, 0.18)
			t.Text = s.Hex("#0f172a")
			t.TextMuted = s.Hex("#64748b")
		}
	case "sepia":
		if t.Dark {
			t = t.WithAccent(s.Hex("#f59e0b"))
			t.Background = s.Hex("#1d1811")
			t.Surface = s.Hex("#292119")
			t.SurfaceHover = s.Hex("#342a1e")
			t.SurfacePressed = s.Hex("#403324")
			t.Border = s.RGBA(179, 162, 132, 0.18)
			t.Text = s.Hex("#f0e6d2")
			t.TextMuted = s.Hex("#b3a284")
		} else {
			t = t.WithAccent(s.Hex("#b45309"))
			t.Background = s.Hex("#fbf7ef")
			t.Surface = s.Hex("#f3ecdd")
			t.SurfaceHover = s.Hex("#ece1cb")
			t.SurfacePressed = s.Hex("#e2d3b5")
			t.Border = s.RGBA(138, 122, 95, 0.22)
			t.Text = s.Hex("#3f3423")
			t.TextMuted = s.Hex("#8a7a5f")
		}
	}
	return t
}
