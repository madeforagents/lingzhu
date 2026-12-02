package components

import (
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// ShimmerProps is the text of a shimmer and the colors its wave runs between.
type ShimmerProps struct {
	Text string
	Base ui.Color
	Peak ui.Color
}

// The wave's period, and the width of its lit window on each side of its centre, in characters.
const (
	shimmerPeriod = 1200 * time.Millisecond
	shimmerWindow = 1.1
)

// Shimmer draws text whose characters brighten in a wave, as opencode shows the reply that is working: the window enters from the left, crosses the text every period and leaves on the right. It asks for frames while it runs, and holds the base color where the desktop asks for less motion, as a status that is not moving.
func Shimmer(c *ui.Context, p ShimmerProps) ui.Element {
	runes := []rune(p.Text)
	if len(runes) == 0 || c.Preferences().ReduceMotion {
		return ui.RichText(c, ui.Span{Text: p.Text, Color: p.Base})
	}
	c.AnimationFrame()
	period := float64(shimmerPeriod)
	u := math.Mod(float64(c.Now().UnixNano()), period) / period
	centre := u*(float64(len(runes))+2*shimmerWindow) - shimmerWindow
	spans := make([]ui.Span, 0, len(runes))
	for i, r := range runes {
		lit := float32(max(0, 1-math.Abs(float64(i)+0.5-centre)/shimmerWindow))
		spans = append(spans, ui.Span{Text: string(r), Color: p.Base.Mix(p.Peak, lit*lit*(3-2*lit))})
	}
	return ui.RichText(c, spans...)
}
