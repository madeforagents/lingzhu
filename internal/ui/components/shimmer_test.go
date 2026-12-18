package components

import (
	"bytes"
	"testing"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// A band runs 140 wide across the label at the sweep speed, one pass per span over speed.
func TestShimmerBandGeometry(t *testing.T) {
	band := shimmerBandFor(50, 145)
	if band.x0 != -shimmerBandWidth || band.x1 != 50 {
		t.Fatalf("band runs %v to %v", band.x0, band.x1)
	}
	if want := float64(190) / 145; abs64(band.period-want) > 1e-6 {
		t.Fatalf("period %.4f, want %.4f", band.period, want)
	}
	if left := sweepLeft(band, 0); left != -shimmerBandWidth {
		t.Errorf("start left %v", left)
	}
	if left := sweepLeft(band, 1); left != 50 {
		t.Errorf("end left %v", left)
	}
}

// A relabel keeps the band where it was and speeds up only enough to clear wider words by pass end.
func TestShimmerFinishPass(t *testing.T) {
	was := shimmerBandFor(50, 145)
	at := float32(0.3)
	here := sweepLeft(was, at)
	fin := finishSweepPass(was, 120, at)
	if got := sweepLeft(fin, at); abs32(got-here) > 0.01 {
		t.Errorf("the band jumped from %v to %v", here, got)
	}
	if end := sweepLeft(fin, 1); end < 120 {
		t.Errorf("the pass ends at %v, short of the new width", end)
	}
	if fin.period != was.period {
		t.Errorf("period %v, want old %v", fin.period, was.period)
	}
	narrow := finishSweepPass(was, 20, at)
	if abs32(narrow.x1-narrow.x0-(was.x1-was.x0)) > 0.01 {
		t.Errorf("a narrower label changed speed: %v to %v", narrow.x0, narrow.x1)
	}
}

// A shimmer offset from the window's edge sweeps immediately over its own text.
func TestShimmerOffsetStartsImmediately(t *testing.T) {
	view := func() {
		ui.Box().Style(s.Width(400), s.Height(40), s.Background(s.Palette.Surface)).Children(func() {
			ui.Box().Style(s.Padding(0, 0, 0, 266), s.Width(s.Fill), s.Height(40)).Children(func() {
				Shimmer(ShimmerProps{
					Text: "Working", Base: s.Palette.TextMuted, Peak: s.Palette.Text,
					FontSize: 13, FontWeight: 440,
				})
			})
		})
	}
	tt := ui.NewTester(view, 400, 40)
	tt.Frame()
	first := append([]byte(nil), tt.Image().Pix...)
	tt.Advance(300 * time.Millisecond)
	if bytes.Equal(first, tt.Image().Pix) {
		t.Error("the offset shimmer did not sweep immediately")
	}
	if !tt.FrameRequested() {
		t.Error("the offset shimmer asks for no frames")
	}
}

// The sweep moves and rests as strong still text under Reduce Motion.
func TestShimmerSweepAndReduceMotion(t *testing.T) {
	view := func() {
		ui.Box().Style(s.Width(200), s.Height(40), s.Background(s.Palette.Surface)).Children(func() {
			Shimmer(ShimmerProps{
				Text: "Working", Base: s.Palette.TextMuted, Peak: s.Palette.Text,
				FontSize: 13, FontWeight: 440,
			})
		})
	}
	tt := ui.NewTester(view, 200, 40)
	tt.Frame()
	first := append([]byte(nil), tt.Image().Pix...)
	tt.Advance(250 * time.Millisecond)
	if bytes.Equal(first, tt.Image().Pix) {
		t.Error("the shimmer did not move")
	}

	quiet := ui.NewTester(view, 200, 40)
	quiet.Frame()
	quiet.SetReduceMotion(true)
	quiet.Frame()
	rest := append([]byte(nil), quiet.Image().Pix...)
	quiet.Advance(300 * time.Millisecond)
	if !bytes.Equal(rest, quiet.Image().Pix) {
		t.Error("the shimmer moved under Reduce Motion")
	}
	if quiet.FrameRequested() {
		t.Error("the resting shimmer asks for frames")
	}
}

// Changed words roll into their slot while its width springs from the old label's.
func TestShimmerRollsAndSpringsWidth(t *testing.T) {
	word := ui.NewSignal("Working")
	tt := ui.NewTester(func() {
		ui.Box().Style(s.Width(300), s.Height(60), s.Background(s.Palette.Surface)).Children(func() {
			Shimmer(ShimmerProps{
				TextFunc: func() string { return word.Get() },
				Base:     s.Palette.TextMuted, Peak: s.Palette.Text,
				FontSize: 13, FontWeight: 440,
			})
		})
	}, 300, 60)
	tt.Frame()
	before, ok := tt.Find("Working")
	if !ok {
		t.Fatalf("no first label in %q", tt.Texts())
	}
	word.Set("Waiting for shell")
	tt.Frame()
	first, ok := tt.Find("Waiting for shell")
	if !ok {
		t.Fatalf("no changed label in %q", tt.Texts())
	}
	tt.Advance(120 * time.Millisecond)
	mid, _ := tt.Find("Waiting for shell")
	tt.Advance(600 * time.Millisecond)
	end, ok := tt.Find("Waiting for shell")
	if !ok {
		t.Fatalf("no settled label in %q", tt.Texts())
	}
	if end.W <= before.W {
		t.Fatalf("the long label did not grow: %v to %v", before.W, end.W)
	}
	if first.W >= end.W-0.5 && first.W <= end.W+0.5 {
		t.Errorf("the label width jumped to %v", first.W)
	}
	if mid.W < before.W-0.5 || mid.W > end.W+0.5 {
		t.Errorf("the label width %v is outside the spring from %v to %v", mid.W, before.W, end.W)
	}
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

func abs64(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}
