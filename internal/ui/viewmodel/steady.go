package viewmodel

import "time"

// The status line's steadiness: a new activity shows once it reads steady for settle,
// and a shown one stays for at least dwell, so quick back-and-forth never flashes.
const (
	StatusSettle = 250 * time.Millisecond
	StatusDwell  = 500 * time.Millisecond
)

// SteadyState is the status line holding what it shows across quick activity changes.
type SteadyState struct {
	Shown TurnView
	Since time.Time
	Next  TurnView
	First time.Time
	Held  bool
}

// urgent reports whether an activity must show at once without settle or dwell.
func urgent(view TurnView) bool {
	switch view.Kind {
	case TurnWaitingApproval, TurnWaitingAnswer, TurnRetrying, TurnCompacting:
		return true
	}
	return false
}

// sameWords reports whether two activities say the same words, as Working while a script runs.
func sameWords(a, b TurnView) bool {
	if a.Kind == TurnRetrying || b.Kind == TurnRetrying {
		return false
	}
	if a.Kind != b.Kind {
		return false
	}
	if a.Kind == TurnWaitingSubagents {
		return (a.SubagentCount <= 1) == (b.SubagentCount <= 1)
	}
	return true
}

// Step advances the steady state with the raw phase now, reporting whether the shown line changed.
func (s SteadyState) Step(raw TurnView, now time.Time) (SteadyState, bool) {
	if !raw.Live {
		changed := s.Shown != raw || s.Held || s.Shown.Live
		return SteadyState{Shown: raw}, changed
	}
	if !s.Shown.Live {
		return SteadyState{Shown: raw, Since: now}, true
	}
	old := s.Shown
	urgentRaw := urgent(raw) || urgent(old)
	if old == raw || sameWords(old, raw) {
		next := SteadyState{Shown: raw, Since: s.Since}
		return next, next.Shown != old
	}
	if urgentRaw {
		return SteadyState{Shown: raw, Since: now}, true
	}
	first := s.First
	if !s.Held || !sameWords(s.Next, raw) {
		first = now
	}
	due := first.Add(StatusSettle)
	if dwellDue := s.Since.Add(StatusDwell); dwellDue.After(due) {
		due = dwellDue
	}
	if !now.Before(due) {
		return SteadyState{Shown: raw, Since: now}, true
	}
	return SteadyState{
		Shown: s.Shown,
		Since: s.Since,
		Next:  raw,
		First: first,
		Held:  true,
	}, false
}

// Due gives when a held replacement may show, or the zero time while none waits.
func (s SteadyState) Due() time.Time {
	if !s.Held {
		return time.Time{}
	}
	due := s.First.Add(StatusSettle)
	if dwellDue := s.Since.Add(StatusDwell); dwellDue.After(due) {
		due = dwellDue
	}
	return due
}
