package components

import (
	"strings"

	"github.com/egoist/mygo/ui"
)

// ComposerProps is the message composer: the draft it edits, what it says
// about the model, and what sending, stopping and choosing a model do.
type ComposerProps struct {
	// Text is the draft the field edits.
	Text        *string
	Placeholder string
	// ModelLabel names what answers; ModelLive shows it as configured.
	ModelLabel string
	ModelLive  bool
	// Busy turns the submit button into a stop button while a reply streams.
	Busy bool
	// OnSend sends the text and reports whether it went; the field clears
	// only when it did.
	OnSend func(text string) bool
	OnStop func()
	// OnChange reports the draft after the user edits it, so the app can
	// keep it for the next launch.
	OnChange func(text string)
	// OnModel opens the model settings.
	OnModel func()
	// SendLabel, StopLabel and ModelAccessLabel name the submit button and
	// the model chip for assistive technology.
	SendLabel        string
	StopLabel        string
	ModelAccessLabel string
}

// Composer draws the floating message card: a borderless field, and below it
// the model chip and the contrast send or stop button.
func Composer(c *ui.Context, p ComposerProps) {
	t := c.Theme()
	ui.Column(c).Padding(8, 20, 16, 20).Children(func() {
		card := ui.Column(c).
			FillWidth().
			MaxWidth(840).
			AlignSelf(ui.Center).
			Padding(8).
			Gap(6).
			Radius(12).
			Background(t.Background).
			Border(1, t.Border)
		if t.Dark {
			card.Shadow(0, 4, 18, 0, ui.RGBA(0, 0, 0, 0.35))
		} else {
			card.Shadow(0, 4, 18, 0, ui.RGBA(0, 0, 0, 0.06))
		}
		card.Children(func() {
			in := ui.TextAreaBase(c, p.Text).
				FillWidth().
				Lines(1, 8).
				MinHeight(0).
				Padding(6, 6).
				Placeholder(p.Placeholder).
				AutoFocus()
			in.OnTextKey(func(k ui.TextKey) bool {
				if k.Key != ui.KeyEnter || k.Mods != 0 {
					return false
				}
				if !p.Busy && p.OnSend != nil && p.OnSend(k.Text()) {
					k.SetText("")
				}
				return true
			})
			if in.Changed() && p.OnChange != nil && p.Text != nil {
				p.OnChange(*p.Text)
			}
			ui.Row(c).Height(28).AlignItems(ui.Center).Gap(8).PaddingX(2).Children(func() {
				dot := ui.Transparent
				if p.ModelLive {
					dot = t.Success
				}
				Chip(c, ChipProps{
					Label:       p.ModelLabel,
					Dot:         dot,
					Chevron:     true,
					AccessLabel: p.ModelAccessLabel,
					OnClick:     p.OnModel,
				})
				ui.Spacer(c)
				submitButton(c, p)
			})
		})
	})
}

// submitButton draws the contrast button that sends the draft, or stops the
// reply that is streaming.
func submitButton(c *ui.Context, p ComposerProps) {
	t := c.Theme()
	empty := p.Text == nil || strings.TrimSpace(*p.Text) == ""
	label := p.SendLabel
	if p.Busy {
		label = p.StopLabel
	}
	button := ui.ButtonBase(c).
		Width(28).
		Height(28).
		Radius(6).
		Label(label)
	if !p.Busy {
		button = button.Disabled(empty).DimDisabled(false)
	}
	bg, ink := t.Text, t.Background
	if !p.Busy && empty {
		bg, ink = t.Surface, t.TextMuted
	} else if button.Pressed() {
		button = button.Opacity(0.78)
	} else if button.Hovered() {
		button = button.Opacity(0.9)
	}
	button.Background(bg).Draw(func(painter *ui.Painter, r ui.Rect) {
		if p.Busy {
			drawStopGlyph(painter, r, ink)
		} else {
			drawSendGlyph(painter, r, ink)
		}
	})
	if !button.Clicked() {
		return
	}
	if p.Busy {
		if p.OnStop != nil {
			p.OnStop()
		}
		return
	}
	if p.OnSend != nil && p.Text != nil {
		p.OnSend(*p.Text)
	}
}

// drawSendGlyph draws an arrow pointing up.
func drawSendGlyph(p *ui.Painter, r ui.Rect, ink ui.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.StrokePolyline([][2]float32{{cx, cy + 4}, {cx, cy - 4}}, 1.5, ink)
	p.StrokePolyline([][2]float32{{cx - 4, cy - 1}, {cx, cy - 5}, {cx + 4, cy - 1}}, 1.5, ink)
}

// drawStopGlyph draws a small filled square.
func drawStopGlyph(p *ui.Painter, r ui.Rect, ink ui.Color) {
	cx, cy := r.X+r.W/2, r.Y+r.H/2
	p.Fill(ui.Rect{X: cx - 3.5, Y: cy - 3.5, W: 7, H: 7}, ink, 1.5)
}
