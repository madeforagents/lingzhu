// Package components holds the app's reusable interface pieces, drawn from the theme with no app state.
package components

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The page colors of the default theme, which the window shows before its first frame.
const (
	lightPage = "#fafafa"
	darkPage  = "#080808"
)

// WindowBackground colors the window before its first frame, in the page colors the default theme paints, so it does not flash white as the app starts.
const WindowBackground = "light-dark(" + lightPage + ", " + darkPage + ")"

// palette is one appearance's colors, as OpenCode's tokens name them: the page the window shows, the panel that floats on it, the layers above the panel, and the text and state colors.
type palette struct {
	page, panel, layer1, layer2, layer3 string
	text, muted, accent, ink            string
	danger, warning, success            string
}

// The palettes of each appearance: warm neutrals, a cool slate, or a paper sepia.
var (
	warmLight = palette{
		page: lightPage, panel: "#ffffff", layer1: "#fafafa", layer2: "#f2f2f2", layer3: "#eeeeee",
		text: "#161616", muted: "#5c5c5c", accent: "#3b5cf6", ink: "#3b5cf6",
		danger: "#b82d35", warning: "#cb9f34", success: "#198b43",
	}
	warmDark = palette{
		page: darkPage, panel: "#161616", layer1: "#242424", layer2: "#2e2e2e", layer3: "#3a3a3a",
		text: "#fafafa", muted: "#aeaeae", accent: "#3b5cf6", ink: "#a2bcff",
		danger: "#f17471", warning: "#f2cf76", success: "#6bd586",
	}
	slateLight = palette{
		page: "#eef2f7", panel: "#f8fafc", layer1: "#eef2f6", layer2: "#e2e8f0", layer3: "#d5dee9",
		text: "#0f172a", muted: "#475569", accent: "#2563eb", ink: "#2563eb",
		danger: "#b91c1c", warning: "#b45309", success: "#15803d",
	}
	slateDark = palette{
		page: "#070d18", panel: "#0f172a", layer1: "#162033", layer2: "#1e293b", layer3: "#334155",
		text: "#e2e8f0", muted: "#94a3b8", accent: "#3b82f6", ink: "#93c5fd",
		danger: "#f87171", warning: "#fbbf24", success: "#4ade80",
	}
	sepiaLight = palette{
		page: "#f6f0e4", panel: "#fbf7ef", layer1: "#f3ecdd", layer2: "#ece1cb", layer3: "#e2d3b5",
		text: "#3f3423", muted: "#7a6a50", accent: "#b45309", ink: "#b45309",
		danger: "#b42318", warning: "#a16207", success: "#3f6212",
	}
	sepiaDark = palette{
		page: "#120e09", panel: "#1d1811", layer1: "#292119", layer2: "#342a1e", layer3: "#403324",
		text: "#f0e6d2", muted: "#b3a284", accent: "#f59e0b", ink: "#fbbf24",
		danger: "#f87171", warning: "#f2cf76", success: "#86efac",
	}
)

// The colors the window's theme has no field for: the panel that floats on the page, the raised face of menus and dialogs, and the composer docked on the panel, which steps up a layer in the dark to stand out. SetVariant switches them and the views read them through these signals. They are written from a Watch's apply, and read everywhere a style is made, so they opt in to writes from the view.
var (
	panelColor  = ui.NewSignal(pair(warmLight.panel, warmDark.panel)).OwnedWrite()
	raisedColor = ui.NewSignal(pair(warmLight.layer1, warmDark.layer1)).OwnedWrite()
	dockColor   = ui.NewSignal(pair(warmLight.panel, warmDark.layer1)).OwnedWrite()
)

// pair returns a color of the light and dark appearances.
func pair(light, dark string) s.Color {
	return s.LightDark(s.Hex(light), s.Hex(dark))
}

// PanelColor is the color of the panels that float on the page, which a view gives to s.Background to follow the theme's variant.
func PanelColor() func() s.Color {
	return panelColor.Get
}

// LayerColor is the color of the raised face of menus and dialogs, which a view gives to s.Background to follow the theme's variant.
func LayerColor() func() s.Color {
	return raisedColor.Get
}

// SetVariant switches the colors the theme has no field for to the named variant's; unknown names keep the default.
func SetVariant(variant string) {
	light, dark := variantPalettes(variant)
	panelColor.Set(pair(light.panel, dark.panel))
	raisedColor.Set(pair(light.layer1, dark.layer1))
	dockColor.Set(pair(light.panel, dark.layer1))
}

// variantPalettes returns the light and dark palettes of a variant.
func variantPalettes(variant string) (light, dark palette) {
	switch variant {
	case "slate":
		return slateLight, slateDark
	case "sepia":
		return sepiaLight, sepiaDark
	}
	return warmLight, warmDark
}

// Theme is the app's look under the default warm neutrals: a darker page with lighter panels, hairline edges and the theme's default spacing, on the system's light or dark appearance.
func Theme(base *ui.Theme) *ui.Theme {
	return theme(base, warmLight, warmDark)
}

// ThemeVariant is Theme under a named palette: the default warm neutrals, a cool slate, or a paper sepia. Unknown names keep the default.
func ThemeVariant(base *ui.Theme, variant string) *ui.Theme {
	light, dark := variantPalettes(variant)
	return theme(base, light, dark)
}

// theme paints the window's theme from a variant's palettes: the page as its background, the second layer as its surface, and overlays rather than new colors for hover and press. The accent is the lighter ink in the dark, where it must stand out as text on the panel.
func theme(base *ui.Theme, light, dark palette) *ui.Theme {
	p := light
	accent := s.Hex(p.accent)
	if base.Dark {
		p = dark
		accent = s.Hex(p.ink)
	}
	t := base.WithAccent(accent)
	t.Background = s.Hex(p.page)
	t.Surface = s.Hex(p.layer2)
	t.Text = s.Hex(p.text)
	t.TextMuted = s.Hex(p.muted)
	t.Danger = s.Hex(p.danger)
	t.Warning = s.Hex(p.warning)
	t.Success = s.Hex(p.success)
	t.Inverse = s.Hex(p.layer1)
	t.InverseText = s.Hex(p.text)
	if base.Dark {
		t.SurfaceHover = t.Surface.Mix(s.RGB(255, 255, 255), 0.06)
		t.SurfacePressed = t.Surface.Mix(s.RGB(255, 255, 255), 0.10)
		t.Border = s.RGBA(255, 255, 255, 0.10)
		t.BorderStrong = s.RGBA(255, 255, 255, 0.20)
		t.Selection = accent.Alpha(0.40)
		t.Focus = accent
		t.Scrollbar = s.RGBA(255, 255, 255, 0.18)
	} else {
		t.SurfaceHover = t.Surface.Mix(s.RGB(0, 0, 0), 0.04)
		t.SurfacePressed = t.Surface.Mix(s.RGB(0, 0, 0), 0.08)
		t.Border = s.RGBA(0, 0, 0, 0.10)
		t.BorderStrong = s.RGBA(0, 0, 0, 0.20)
		t.Selection = accent.Alpha(0.20)
		t.Focus = accent.Mix(s.RGB(255, 255, 255), 0.30)
		t.Scrollbar = s.RGBA(0, 0, 0, 0.18)
	}
	t.Radius = 6
	t.Spacing = 4
	return t
}

// The shadows of what floats, which OpenCode draws instead of borders: a hairline ring first, then the drop.
var (
	ringShadow = s.BoxShadow{Spread: 0.5, Color: s.RGBA(0, 0, 0, 0.12)}
	softShadow = s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(0, 0, 0, 0.30))
	deepShadow = s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(0, 0, 0, 0.42))
)

// Raised is the elevation of a panel that floats on the page.
func Raised() s.Attr {
	return s.Shadow(ringShadow, s.BoxShadow{Y: 1, Blur: 2, Spread: -1, Color: softShadow}, s.BoxShadow{Y: 2, Blur: 4, Color: softShadow})
}

// Floating is the elevation of a menu or a popover.
func Floating() s.Attr {
	return s.Shadow(ringShadow, s.BoxShadow{Y: 4, Blur: 8, Color: deepShadow}, s.BoxShadow{Y: 8, Blur: 16, Color: softShadow})
}

// Overlay is the elevation of a dialog.
func Overlay() s.Attr {
	return s.Shadow(ringShadow, s.BoxShadow{Y: 8, Blur: 16, Color: deepShadow}, s.BoxShadow{Y: 16, Blur: 32, Color: softShadow})
}

// OverlayHover is the translucent layer a control takes under the pointer.
func OverlayHover() s.Color {
	return s.LightDark(s.RGBA(0, 0, 0, 0.04), s.RGBA(255, 255, 255, 0.06))
}

// OverlayPressed is the translucent layer a control takes while pressed.
func OverlayPressed() s.Color {
	return s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.10))
}
