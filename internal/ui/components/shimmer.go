package components

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ShimmerProps is the text of a shimmer and the colors its wave runs between.
type ShimmerProps struct {
	Text string
	Base s.Color
	Peak s.Color
}

// The wave's period, and the width of its lit window on each side of its centre, in characters.
const (
	shimmerPeriod = 1200 * time.Millisecond
	shimmerWindow = 1.1
)

// Shimmer draws text whose characters brighten in a wave, as opencode shows the reply that is working: the window enters from the left, crosses the text every period and leaves on the right. It asks for frames while it runs, and holds the base color where the desktop asks for less motion, as a status that is not moving.
func Shimmer(p ShimmerProps) ui.Element {
	c := ui.Current()
	runes := []rune(p.Text)
	if len(runes) == 0 {
		return ui.RichText(func() { ui.Text(p.Text).Style(s.TextColor(p.Base)) })
	}
	still := ui.NewMemo(func() bool { return c.Preferences().ReduceMotion })
	phase := ui.NewSignal(float64(0))
	ui.OnFrame(func(f ui.Frame) bool {
		period := float64(shimmerPeriod)
		phase.Set(math.Mod(phase.Peek()+float64(f.Delta), period))
		return true
	})
	return ui.Spans(func() []ui.Span {
		reduce := still.Get()
		u := phase.Get() / float64(shimmerPeriod)
		centre := u*(float64(len(runes))+2*shimmerWindow) - shimmerWindow
		spans := make([]ui.Span, 0, len(runes))
		for i, r := range runes {
			lit := float32(max(0, 1-math.Abs(float64(i)+0.5-centre)/shimmerWindow))
			if reduce {
				lit = 0
			}
			spans = append(spans, ui.Span{Text: string(r), Style: s.TextColor(p.Base.Mix(p.Peak, lit*lit*(3-2*lit)))})
		}
		return spans
	})
}
