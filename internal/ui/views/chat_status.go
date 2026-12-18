package views

import (
	"fmt"
	"math"
	"time"

	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	statusFlightGate   = 380 * time.Millisecond
	statusRevealEdge   = 12.0
	statusRevealMax    = 0.48
	statusWaitingSpeed = 190.0
	statusFadeOut      = 90 * time.Millisecond
	statusFadeIn       = 140 * time.Millisecond
	tailLiveHeight     = 36
	tailFooterHeight   = 28
	tailFooterTop      = 8
	tailFooterLine     = 20
	statusRowTop       = 7
	statusRowHeight    = 24
)

var statusStringFont = s.Of(s.FontSize(13), s.FontWeight(440))

// liveStatus reports whether a turn's tail shows the running status line.
func liveStatus(view viewmodel.TurnView, tail viewmodel.Tail, text locales.Messages) bool {
	return tail.Last && view.Live && view.Status(text) != ""
}

// tailHasFooter reports whether a turn's tail shows a footer.
func tailHasFooter(view viewmodel.TurnView, tail viewmodel.Tail) bool {
	return tail.Copy || tail.Interrupted || tail.Last && view.Kind == viewmodel.TurnInterrupted
}

// findTail returns the current tail of the row keyed key.
func findTail(host ChatHost, convID uint64, key string) viewmodel.Tail {
	for _, row := range host.Rows(convID) {
		if row.Kind == viewmodel.RowTail && fmt.Sprint(row.Key) == key {
			return row.Tail
		}
	}
	return viewmodel.Tail{}
}

// tailRow draws a turn's tail in the timeline: its status while running, then its settled footer.
func tailRow(host ChatHost, convID uint64, key string, initial viewmodel.Tail) {
	metaRev := host.MetaRevision()
	timelineRev := host.TimelineRevision()
	c := ui.Current()
	text := host.Text()
	tailNow := func() viewmodel.Tail {
		timelineRev.Get()
		return findTail(host, convID, key)
	}
	tailPeek := func() viewmodel.Tail { return findTail(host, convID, key) }
	rawNow := func() viewmodel.TurnView { return host.TurnView(convID) }
	rawTracked := func() viewmodel.TurnView {
		metaRev.Get()
		return host.TurnView(convID)
	}

	var steady viewmodel.SteadyState
	initialShown := viewmodel.TurnView{}
	if initial.Last {
		steady, _ = steady.Step(host.TurnView(convID), c.Now())
		initialShown = steady.Shown
	}
	shown := ui.NewSignal(initialShown)
	retrySecs := ui.NewSignal(retrySeconds(initialShown, c.Now()))
	gateOpen := ui.NewSignal(!host.LaunchPending(convID))

	var settleCancel, retryCancel, gateCancel func()
	var gateEpoch uint64
	quiet := ui.Untrack(func() bool { return c.Preferences().ReduceMotion })
	reveal := &ui.Transition{Animation: ui.Animation{Duration: 320 * time.Millisecond, Ease: ui.Linear}, ClipInset: true}

	waitingShell := text.WaitingShell()
	revealDuration := func(label string) time.Duration {
		speed := 145.0
		if label == waitingShell {
			speed = statusWaitingSpeed
		}
		width := float64(c.ShapeText(label, statusStringFont, 0).Width)
		secs := min((width+statusRevealEdge)/speed, statusRevealMax)
		return max(time.Duration(secs*float64(time.Second)), 10*time.Millisecond)
	}
	var apply func(viewmodel.TurnView)
	apply = func(raw viewmodel.TurnView) {
		now := c.Now()
		next, changed := steady.Step(raw, now)
		steady = next
		if changed {
			shown.Set(next.Shown)
		}
		secs := retrySeconds(next.Shown, now)
		if retrySecs.Peek() != secs {
			retrySecs.Set(secs)
		}
		if settleCancel != nil {
			settleCancel()
			settleCancel = nil
		}
		if due := next.Due(); !due.IsZero() {
			d := max(due.Sub(now), 0)
			settleCancel = c.After(d, func() {
				settleCancel = nil
				apply(rawNow())
			})
		}
		if retryCancel != nil {
			retryCancel()
			retryCancel = nil
		}
		if secs > 0 && next.Shown.RetryAt > 0 {
			at := next.Shown.RetryAt
			nextMs := min(at, at-(int64(secs)*1000-500)+1)
			d := max(time.Duration(nextMs-now.UnixMilli())*time.Millisecond, time.Millisecond)
			retryCancel = c.After(d, func() {
				retryCancel = nil
				apply(rawNow())
			})
		}
	}
	type launchState struct {
		epoch   uint64
		pending bool
	}
	syncLaunch := func(state launchState) {
		if !state.pending {
			if gateCancel != nil {
				gateCancel()
				gateCancel = nil
			}
			gateEpoch = state.epoch
			if !gateOpen.Peek() {
				gateOpen.Set(true)
			}
		} else if state.epoch != gateEpoch || gateCancel == nil {
			gateEpoch = state.epoch
			if gateOpen.Peek() {
				gateOpen.Set(false)
			}
			if gateCancel != nil {
				gateCancel()
			}
			gateCancel = c.After(statusFlightGate, func() {
				gateCancel = nil
				host.LaunchDone(convID)
				if c.Preferences().ReduceMotion {
					reveal.Animation = ui.Animation{Duration: -1}
				} else {
					reveal.Animation = ui.Animation{Duration: revealDuration(shown.Peek().Status(text)), Ease: ui.Linear}
				}
				gateOpen.Set(true)
			})
		}
	}
	if initial.Last {
		ui.Watch(rawTracked, func(raw, _ viewmodel.TurnView) { apply(raw) })
		ui.Watch(func() launchState {
			metaRev.Get()
			return launchState{epoch: host.FlightEpoch(convID), pending: host.LaunchPending(convID)}
		}, func(state, _ launchState) { syncLaunch(state) })
		ui.OnCleanup(func() {
			if settleCancel != nil {
				settleCancel()
			}
			if retryCancel != nil {
				retryCancel()
			}
			if gateCancel != nil {
				gateCancel()
			}
		})
	}

	statusText := func() string { return shown.Get().Status(text) }
	isLive := func() bool { return liveStatus(shown.Get(), tailNow(), text) }
	height := func() float32 {
		tail := tailNow()
		live := liveStatus(shown.Get(), tail, text)
		var content float32
		switch {
		case live:
			content = tailLiveHeight + tailReserve(tail)
		case tailHasFooter(shown.Get(), tail):
			content = tailFooterHeight
		case tail.Last:
			content = tailLiveHeight
		}
		if !tail.Last {
			content += viewmodel.GapTurn
		}
		return content
	}

	workFade := &ui.Transition{
		Animation:    ui.Animation{Duration: statusFadeIn, Ease: ui.EaseOut},
		Opacity:      true,
		ExitDuration: statusFadeOut,
		ExitEase:     ui.EaseIn,
		ExitDelay:    -1,
		AfterExits:   true,
	}
	footFade := &ui.Transition{
		Animation:    ui.Animation{Duration: statusFadeIn, Ease: ui.EaseOut},
		Opacity:      true,
		ExitDuration: statusFadeOut,
		ExitEase:     ui.EaseIn,
		ExitDelay:    -1,
		AfterExits:   true,
	}
	if quiet {
		workFade.Animation = ui.Animation{Duration: -1}
		workFade.ExitDuration = -1
		footFade.Animation = ui.Animation{Duration: -1}
		footFade.ExitDuration = -1
	}

	working := func() {
		ui.Box().
			Style(
				s.Width(s.Fill),
				s.Height(func() float32 { return tailLiveHeight + tailReserve(tailNow()) }),
				s.Padding(statusRowTop, 0, 0, 0),
				ui.Animate(workFade), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).
			Children(func() {
				ui.Row().
					Style(
						s.Width(s.Fill), s.Height(statusRowHeight), s.Align(s.Center), s.Gap(8),
						ui.Animate(&ui.Transition{
							Animation:    fadeAnimation,
							Opacity:      true,
							ExitDuration: statusFadeOut,
							ExitEase:     ui.EaseIn,
						}),
						s.Exit(s.Opacity(0)),
						s.Opacity(func() float32 {
							if gateOpen.Get() {
								return 1
							}
							return 0
						}),
					).
					Role(ui.RoleStatus).
					Label(statusText).
					Children(func() {
						ui.Row().
							Style(
								s.Align(s.Center), s.NoShrink(true),
								ui.Animate(reveal),
								s.ClipInset(func() s.Inset {
									if gateOpen.Get() {
										return s.Inset{}
									}
									return s.Inset{Right: 100, Percent: true}
								}),
							).
							Children(func() {
								components.Shimmer(components.ShimmerProps{
									TextFunc:   statusText,
									Base:       s.Palette.TextMuted,
									Peak:       s.Palette.Text,
									FontSize:   13,
									FontWeight: 440,
									SpeedFunc: func(label string) float32 {
										if label == waitingShell {
											return statusWaitingSpeed
										}
										return 145
									},
								}).AccessHidden(true)
							})
						ui.Show(
							func() bool { return shown.Get().Heading != "" },
							func() {
								ui.Text(func() string { return shown.Get().Heading }).
									Style(
										s.FontSize(13), s.FontWeight(440), s.TextColor(s.Palette.TextMuted),
										s.MaxLines(1), s.Shrink(1), s.MinWidth(0),
									).
									ContentTransition(ui.ContentTransition{Morph: true, Animation: slideAnimation})
							},
						)
						ui.Show(
							func() bool { return shown.Get().Kind == viewmodel.TurnRetrying },
							func() {
								ui.Text(func() string {
									return shown.Get().RetryNote(text, retrySecs.Get())
								}).
									Style(
										s.FontSize(13), s.FontWeight(440), s.FontFeatures("\"tnum\""), s.TextColor(s.Palette.TextMuted),
										s.MaxLines(1), s.MaxWidth(320), s.Shrink(1), s.MinWidth(0),
									).
									Tooltip(func() string { return shown.Get().RetryMessage })
							},
						)
					})
			})
	}
	footer := func() {
		ui.Box().
			Style(
				s.Width(s.Fill), s.Height(tailFooterHeight), s.Padding(tailFooterTop, 0, 0, 0),
				ui.Animate(footFade), s.Enter(s.Opacity(0)), s.Exit(s.Opacity(0)),
			).
			Children(func() {
				ui.Row().
					Style(s.Width(s.Fill), s.Margin(0, 0, 0, -3), s.Height(tailFooterLine), s.Align(s.Center), s.Gap(4)).
					Children(func() {
						ui.Show(
							func() bool {
								tail := tailNow()
								return tail.Interrupted || tail.Last && shown.Get().Kind == viewmodel.TurnInterrupted
							},
							func() {
								ui.Text(text.Interrupted()).
									Style(
										s.Padding(0, 0, 0, 3), s.FontSize(12), s.FontWeight(440),
										s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
									)
							},
						)
						ui.Show(
							func() bool {
								tail := tailNow()
								return tail.Copy && !(tail.Last && shown.Get().Stopping)
							},
							func() {
								components.CopyButton(host.CopierFunc(fmt.Sprintf("%d:tail-copy:%s", convID, key), func() string {
									tail := tailPeek()
									if tail.Part != nil {
										return tail.Part.Text
									}
									if tail.Message != nil {
										return tail.Message.Text
									}
									return ""
								}))
							},
						)
						ui.Show(
							func() bool { return tailNow().Cost != "" },
							func() {
								ui.Text(func() string { return tailNow().Cost }).
									Style(
										s.FontSize(12), s.FontWeight(440), s.LineHeight(1.5),
										s.TextColor(s.Palette.TextMuted), s.NoShrink(true),
									)
							},
						)
					})
			})
	}

	ui.Box().
		Style(
			s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center), s.NoShrink(true),
			s.Height(height),
		).
		Children(func() {
			ui.Show(isLive, working, footer)
		})
}

// retrySeconds returns the seconds left until the next retry attempt, or -1 when none counts down.
func retrySeconds(view viewmodel.TurnView, now time.Time) int {
	if view.Kind != viewmodel.TurnRetrying || view.RetryAt <= 0 {
		return -1
	}
	secs := int(math.Round(float64(view.RetryAt-now.UnixMilli()) / 1000))
	return max(secs, 0)
}
