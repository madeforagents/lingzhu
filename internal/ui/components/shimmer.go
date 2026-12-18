package components

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/shader"
)

// ShimmerProps is the text of a shimmer and the colors its wave runs between.
type ShimmerProps struct {
	Text     string
	TextFunc func() string
	Base     s.Color
	Peak     s.Color
	FontSize float32
	// FontWeight defaults to 440 when zero.
	FontWeight s.Weight
	// Speed is the sweep's speed in DIPs per second; defaults to 145.
	Speed float32
	// SpeedFunc overrides Speed per label, as the shell wait sweeps faster.
	SpeedFunc func(text string) float32
}

const (
	shimmerBandWidth           = 140.0
	shimmerSpeed               = 145.0
	shimmerIntensity           = 0.85
	shimmerFontSize            = 13.0
	shimmerWeight     s.Weight = 440
	shimmerStrong     s.Weight = 530
	shimmerWordPad             = 8.0
	shimmerRollPeriod          = 360 * time.Millisecond
)

var (
	shimmerShader = shader.MustCompile(`package main

var BandLeft float
var BandW float
var Soft float
var UseBand float
var Pad float
var WinH float
var Col vec4

func Fragment(dst vec4, pos vec2) vec4 {
	a := Col.a
	if Pad > 0.0 {
		y := pos.y
		other := WinH - y
		if other < y {
			y = other
		}
		if y <= 0.0 {
			a = 0.0
		} else if y < Pad {
			a = a * y / Pad
		}
	}
	if UseBand > 0.5 && Soft > 0.0 {
		local := pos.x - BandLeft
		edge := local
		if BandW-local < edge {
			edge = BandW - local
		}
		m := 0.0
		if edge > 0.0 {
			m = edge / Soft
			if m > 1.0 {
				m = 1.0
			}
			m = m * m * (3.0 - 2.0 * m)
		}
		a = a * m
	}
	return vec4(Col.r*a, Col.g*a, Col.b*a, a)
}
`)
	shimmerBandLeft = shimmerShader.Uniform("BandLeft")
	shimmerBandW    = shimmerShader.Uniform("BandW")
	shimmerSoft     = shimmerShader.Uniform("Soft")
	shimmerUseBand  = shimmerShader.Uniform("UseBand")
	shimmerPad      = shimmerShader.Uniform("Pad")
	shimmerWinH     = shimmerShader.Uniform("WinH")
	shimmerCol      = shimmerShader.Uniform("Col")
	shimmerWhite    = s.RGBA(255, 255, 255, 1)
)

// sweepBand is a sweep's left-edge path over one pass of the run.
type sweepBand struct {
	x0, x1 float32
	period float64
}

type shimmerFinish struct {
	was  sweepBand
	pass sweepBand
	at   time.Time
	end  time.Time
}

// shimmerBandFor lays a band width wide over a label, its left edge running x0 to x1 once a period.
func shimmerBandFor(width, speed float32) sweepBand {
	if speed <= 0 {
		speed = shimmerSpeed
	}
	band := float32(shimmerBandWidth)
	span := width + band
	period := float64(span / max(speed, 20))
	if period <= 0 {
		period = time.Millisecond.Seconds()
	}
	return sweepBand{x0: -band, x1: width, period: period}
}

// sweepPhase gives how far into a pass counted from origin t is, from 0 to 1.
func sweepPhase(t, origin time.Time, period float64) float32 {
	if period <= 0 {
		return 0
	}
	x := t.Sub(origin).Seconds() / period
	return float32(x - math.Floor(x))
}

// sweepLeft gives a band's left edge at a pass phase.
func sweepLeft(b sweepBand, phase float32) float32 {
	return b.x0 + phase*(b.x1-b.x0)
}

// passEnd gives the end of the pass counted from origin that at falls in.
func passEnd(at, origin time.Time, period float64) time.Time {
	if period <= 0 {
		return at.Add(10 * time.Millisecond)
	}
	pass := math.Floor(at.Sub(origin).Seconds() / period)
	end := origin.Add(time.Duration((pass + 1) * period * float64(time.Second)))
	if !end.After(at) {
		return at.Add(10 * time.Millisecond)
	}
	return end
}

// finishSweepPass carries a sweep from where it stood at phase at, speeding up only enough to clear newWidth by pass end.
func finishSweepPass(was sweepBand, newWidth, at float32) sweepBand {
	at = min(max(at, 0), 1)
	here := sweepLeft(was, at)
	speed := was.x1 - was.x0
	left := max(1-at, 1e-3)
	slope := speed
	if speed >= 0 {
		slope = max(speed, (newWidth-here)/left)
	} else {
		slope = min(speed, (-shimmerBandWidth-here)/left)
	}
	return sweepBand{x0: here - at*slope, x1: here + left*slope, period: was.period}
}

// shimmerRollEase eases a word roll out over its period.
func shimmerRollEase(t float32) float32 {
	t = min(max(t, 0), 1)
	rem := 1 - t
	return 1 - rem*rem*rem
}

// Shimmer draws text with a wide soft band sweeping left to right, rolling changed words and resting strong under Reduce Motion.
func Shimmer(p ShimmerProps) ui.Element {
	c := ui.Current()
	size := p.FontSize
	if size <= 0 {
		size = shimmerFontSize
	}
	weight := p.FontWeight
	if weight <= 0 {
		weight = shimmerWeight
	}
	textOf := func() string {
		if p.TextFunc != nil {
			return p.TextFunc()
		}
		return p.Text
	}
	shapeFont := func(reduced bool) s.Attr {
		w := weight
		if reduced {
			w = shimmerStrong
		}
		return s.Of(s.FontSize(size), s.FontWeight(w))
	}
	speedOf := func(text string) float32 {
		if p.SpeedFunc != nil {
			return p.SpeedFunc(text)
		}
		if p.Speed > 0 {
			return p.Speed
		}
		return shimmerSpeed
	}
	current := ui.NewMemo(textOf)
	font := shapeFont(false)
	values := shimmerShader.NewValues()
	origin := time.Time{}
	var finishing *shimmerFinish
	lastText := ""
	lastWidth := float32(0)
	lastSpeed := float32(0)
	rollFrom := ""
	rollStart := time.Time{}
	rolling := false

	finalizeFinish := func() {
		if finishing != nil {
			origin = finishing.end
			finishing = nil
		}
	}
	relabel := func(now time.Time, oldWidth, oldSpeed float32, newWidth float32) {
		if finishing != nil && !now.Before(finishing.end) {
			finalizeFinish()
		}
		if finishing == nil {
			was := shimmerBandFor(oldWidth, oldSpeed)
			at := sweepPhase(now, origin, was.period)
			finishing = &shimmerFinish{
				was:  was,
				pass: finishSweepPass(was, newWidth, at),
				at:   now,
				end:  passEnd(now, origin, was.period),
			}
			return
		}
		was := finishing.was
		oldPass := math.Floor(finishing.at.Sub(origin).Seconds() / was.period)
		nowPass := math.Floor(now.Sub(origin).Seconds() / was.period)
		if nowPass != oldPass {
			was = shimmerBandFor(oldWidth, oldSpeed)
			at := sweepPhase(now, origin, was.period)
			finishing = &shimmerFinish{
				was:  was,
				pass: finishSweepPass(was, newWidth, at),
				at:   now,
				end:  passEnd(now, origin, was.period),
			}
			return
		}
		at := sweepPhase(now, origin, was.period)
		finishing.pass = finishSweepPass(finishing.pass, newWidth, at)
		finishing.at = now
	}
	drawFace := func(paint *ui.Painter, r ui.Rect, layout *ui.TextLayout, top float32, color s.Color, bandLeft float32, useBand bool, pad, winH float32) {
		if !useBand && pad <= 0 {
			paint.Text(layout, r.X, top, color)
			return
		}
		values.Float(shimmerBandLeft, bandLeft).
			Float(shimmerBandW, shimmerBandWidth).
			Float(shimmerSoft, shimmerBandWidth/2).
			Float(shimmerPad, pad).
			Float(shimmerWinH, winH).
			Color(shimmerCol, color)
		if useBand {
			values.Float(shimmerUseBand, 1)
		} else {
			values.Float(shimmerUseBand, 0)
		}
		box := ui.Rect{X: r.X, Y: r.Y - pad, W: max(r.W, layout.Width), H: winH}
		shimmerShader.Fill(paint, box, shader.Options{Values: values}, func() {
			paint.Text(layout, r.X, top, shimmerWhite)
		})
	}

	return ui.Box().
		Label(func() string { return current.Get() }).
		Style(
			s.Width(func() float32 {
				return c.ShapeText(current.Get(), shapeFont(c.Preferences().ReduceMotion), 0).Width
			}),
			s.Height(func() float32 {
				return c.ShapeText(current.Get(), shapeFont(c.Preferences().ReduceMotion), 0).Height
			}),
			s.NoShrink(true),
			ui.Animate(&ui.Transition{Animation: ui.Animation{Spring: ui.SpringOptions{Duration: shimmerRollPeriod, Bounce: 0}}, Width: true}),
		).
		Draw(func(paint *ui.Painter, r ui.Rect) {
			text := current.Peek()
			now := paint.Now()
			if origin.IsZero() {
				origin = now
			}
			speed := speedOf(text)
			if paint.ReduceMotion() {
				rolling = false
				finishing = nil
				fontReduced := shapeFont(true)
				layout := paint.ShapeText(text, fontReduced, 0)
				paint.Text(layout, r.X, r.Y, p.Peak)
				lastText, lastWidth, lastSpeed = text, layout.Width, speed
				return
			}
			layout := paint.ShapeText(text, font, 0)
			w := layout.Width
			if lastText == "" {
				lastText, lastWidth, lastSpeed = text, w, speed
			} else if text != lastText {
				relabel(now, lastWidth, lastSpeed, w)
				rollFrom = lastText
				rollStart = now
				rolling = true
				lastText, lastWidth, lastSpeed = text, w, speed
			} else {
				lastSpeed = speed
			}
			if finishing != nil && !now.Before(finishing.end) {
				finalizeFinish()
			}
			paint.AnimationFrame()
			band := shimmerBandFor(w, speed)
			var left float32
			switch {
			case finishing != nil:
				phase := sweepPhase(now, origin, finishing.was.period)
				left = sweepLeft(finishing.pass, phase)
			default:
				left = sweepLeft(band, sweepPhase(now, origin, band.period))
			}
			lit := p.Base.Mix(p.Peak, shimmerIntensity)
			progress := float32(1)
			if rolling {
				progress = shimmerRollEase(float32(now.Sub(rollStart)) / float32(shimmerRollPeriod))
				if progress >= 1 {
					rolling = false
				}
			}
			if rolling {
				lineH := layout.Height
				if lineH <= 0 {
					lineH = r.H
				}
				pad := float32(shimmerWordPad)
				pitch := lineH + pad
				winH := lineH + 2*pad
				if rollFrom != "" {
					fromLayout := paint.ShapeText(rollFrom, font, 0)
					drawFace(paint, r, fromLayout, r.Y-progress*pitch, p.Base, 0, false, pad, winH)
				}
				drawFace(paint, r, layout, r.Y+(1-progress)*pitch, p.Base, 0, false, pad, winH)
				drawFace(paint, r, layout, r.Y+(1-progress)*pitch, lit, left, true, pad, winH)
				return
			}
			drawFace(paint, r, layout, r.Y, p.Base, 0, false, 0, r.H)
			drawFace(paint, r, layout, r.Y, lit, left, true, 0, r.H)
		})
}
