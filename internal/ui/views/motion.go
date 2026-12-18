package views

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// The timeline's shared motion clock: a zero-bounce spring for sliding and
// layout growth, and short fades for content that leaves or arrives.
var (
	slideAnimation = ui.Animation{
		Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0},
	}
	flightAnimation = ui.Animation{
		Spring: ui.SpringOptions{Duration: 380 * time.Millisecond, Bounce: 0},
	}
	fadeAnimation  = ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut}
	panelAnimation = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.EaseOut}
)

// panelTransition opens and closes a disclosure body by growing and shrinking its room.
var panelTransition = &ui.Transition{Animation: panelAnimation}

// flightKey names one sent message's flight from the composer to the timeline.
type flightKey struct {
	convID uint64
	epoch  uint64
}

// arrivalFrames glow a user message as it arrives, rising and fading away.
var arrivalFrames = []ui.Keyframe{
	{At: 0, Value: 0},
	{At: 160 * time.Millisecond, Value: 1, Ease: ui.EaseOut},
	{At: 480 * time.Millisecond, Value: 0.55},
	{At: 1100 * time.Millisecond, Value: 0, Ease: ui.EaseOut},
}
