package views

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Compaction divider sweep: a light gathers along the hairlines toward the label each cycle.
const (
	compactionCycle       = 3.2
	compactionRamp        = 0.7
	compactionLineOpacity = 0.6
	compactionBeam        = 0.4
	compactionSlideStart  = -1.0
	compactionSlideEnd    = 2.5
	compactionPeak        = 0.65
)

var (
	compactionTravelEase = ui.CubicBezier(0.4, 0, 0.6, 1)
	compactionRiseEase   = ui.CubicBezier(0.4, 0, 0.6, 1)
	compactionGlintRise  = ui.CubicBezier(0.2, 0.8, 0.2, 1)
	compactionGlintFall  = ui.CubicBezier(0.4, 0, 0.6, 1)
	compactionLabelFont  = s.Of(s.FontSize(13), s.FontWeight(440))
)

// compactionRow marks where older messages were summarized, opening to the summary the model keeps in their place.
func compactionRow(host ChatHost, convID uint64, running bool) {
	rev := host.MetaRevision()
	key := fmt.Sprintf("%d:compaction", convID)
	open := host.OpenPart(key)
	hovered := ui.NewSignal(false)
	text := host.Text()
	var start time.Time
	if running {
		start = ui.Current().Now()
	}
	ui.Column().
		Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center), s.NoShrink(true)).
		Children(func() {
			if running {
				row := activityRow(ui.Row().Style(s.Width(s.Fill)), false).
					Style(s.Align(s.Center), s.Gap(12)).
					Role(ui.RoleStatus).
					Label(text.Compacting())
				row.Children(func() {
					compactionLine(start, false, true)
					compactionRunningLabel(text.Compacting(), start)
					compactionLine(start, true, true)
				})
				return
			}
			disclosure := ui.CollapsibleBase(open)
			row := activityRow(disclosure.Trigger, false).
				Style(
					s.Width(s.Fill), s.Radius(6), s.Align(s.Center), s.Gap(12),
				).
				OnHover(hovered.Set)
			row.Label(text.CompactionDone())
			row.Children(func() {
				compactionLine(start, false, false)
				ui.Row().Style(s.Align(s.Center), s.Gap(6), s.NoShrink(true)).Children(func() {
					ui.Text(text.CompactionDone()).
						Style(s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
					ui.Show(
						func() bool { rev.Get(); return host.ContextTokens(convID) > 0 },
						func() {
							ui.Text(func() string { rev.Get(); return text.ContextTokens(host.ContextTokens(convID)) }).
								Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
						},
					)
					toolArrow(open, hovered)
				})
				compactionLine(start, true, false)
			})
			disclosure.Panel(func(panel ui.Element) {
				panel.Style(s.Width(s.Fill))
				ui.Column().Style(s.Width(s.Fill), s.Padding(detailsTopPadding(false), 0, 6, 0)).Children(func() {
					railColumn(func() {
						ui.ScrollView().Style(s.MaxHeight(320)).Children(func() {
							ui.Text(func() string { rev.Get(); return host.Summary(convID) }).
								Style(s.FontSize(13), s.LineHeight(1.55), s.TextColor(s.Palette.TextMuted)).
								Selectable()
						})
					})
				})
			})
		})
}

// compactionCyclePhase is how far into its sweep cycle the divider is, from 0 to 1.
func compactionCyclePhase(now, start time.Time) float32 {
	if start.IsZero() {
		return 0
	}
	phase := float32(now.Sub(start).Seconds() / compactionCycle)
	return phase - float32(math.Floor(float64(phase)))
}

// compactionTravel is the beam's eased travel over the first 70% of the cycle.
func compactionTravel(t float32) float32 {
	if t <= 0 {
		return 0
	}
	if t >= compactionRamp {
		return 1
	}
	return compactionTravelEase(t / compactionRamp)
}

// compactionLight is the beam's opacity envelope and outer-end clarity at cycle phase t.
func compactionLight(t float32) float32 {
	if t <= 0 || t >= compactionRamp {
		return 0
	}
	var shape float32
	switch {
	case t < 0.14:
		shape = compactionRiseEase(t / 0.14)
	case t < 0.495:
		shape = 1
	case t < 0.7:
		shape = 1 - (t-0.495)/(0.7-0.495)
	default:
		return 0
	}
	peak := float32(compactionBeam * (compactionSlideStart + (compactionSlideEnd-compactionSlideStart)*compactionTravel(t) + compactionPeak))
	ramp := min(max(peak/compactionRamp, 0), 1)
	return shape * ramp
}

// compactionGlint is the label's brighter copy opacity as the lights land on it.
func compactionGlint(t float32) float32 {
	switch {
	case t <= 0.49 || t >= 0.82:
		return 0
	case t < 0.57:
		return 0.75 * compactionGlintRise((t-0.49)/(0.57-0.49))
	default:
		return 0.75 * (1 - compactionGlintFall((t-0.57)/(0.82-0.57)))
	}
}

// compactionRunningLabel draws the running label and warms it as the lights land.
func compactionRunningLabel(words string, start time.Time) ui.Element {
	c := ui.Current()
	return ui.Box().
		AccessHidden(true).
		Style(
			s.Height(16),
			s.Width(func() float32 { return c.ShapeText(words, compactionLabelFont, 0).Width }),
			s.NoShrink(true),
		).
		Draw(func(paint *ui.Painter, r ui.Rect) {
			layout := paint.ShapeText(words, compactionLabelFont, 0)
			paint.Text(layout, r.X, r.Y, s.Palette.TextMuted.Alpha(0.68))
			if paint.ReduceMotion() {
				return
			}
			phase := compactionCyclePhase(paint.Now(), start)
			if glint := compactionGlint(phase); glint > 0 {
				paint.Text(layout, r.X, r.Y, s.Palette.TextMuted.Alpha(glint))
			}
			paint.AnimationFrame()
		})
}

// compactionLine draws a hairline that clears at its outer end and carries the running beam.
func compactionLine(start time.Time, end, running bool) ui.Element {
	return ui.Box().
		Style(s.Height(1), s.Grow(1), s.MinWidth(24)).
		AccessHidden(true).
		Draw(func(paint *ui.Painter, r ui.Rect) {
			strong := s.Palette.BorderStrong
			ink := strong
			if running {
				ink = strong.Alpha(compactionLineOpacity)
			}
			clear := strong.Alpha(0)
			var base ui.LinearGradient
			if end {
				base = ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{Color: ink, At: 0},
					{Color: ink, At: 1 - compactionRamp},
					{Color: clear, At: 1},
				}}
			} else {
				base = ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{Color: clear, At: 0},
					{Color: ink, At: compactionRamp},
					{Color: ink, At: 1},
				}}
			}
			paint.FillGradient(r, base, 0)
			if !running || paint.ReduceMotion() {
				return
			}
			phase := compactionCyclePhase(paint.Now(), start)
			opacity := compactionLight(phase)
			if opacity > 0 {
				beamW := float32(compactionBeam) * r.W
				slide := float32(compactionSlideStart + (compactionSlideEnd-compactionSlideStart)*compactionTravel(phase))
				var x float32
				if end {
					x = r.X + r.W - (slide+1)*beamW
				} else {
					x = r.X + slide*beamW
				}
				peak := s.Palette.TextMuted.Alpha(0.55 * opacity)
				beamClear := s.Palette.TextMuted.Alpha(0)
				peakAt := float32(compactionPeak)
				if end {
					peakAt = 1 - compactionPeak
				}
				beam := ui.LinearGradient{Angle: 90, Stops: []ui.GradientStop{
					{Color: beamClear, At: 0},
					{Color: peak, At: peakAt},
					{Color: beamClear, At: 1},
				}}
				paint.Clip(r, 0, func() {
					paint.FillGradient(ui.Rect{X: x, Y: r.Y, W: beamW, H: r.H}, beam, 0)
				})
			}
			paint.AnimationFrame()
		})
}
