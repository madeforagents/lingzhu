package views

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// The offer measures the last row's box: a nudge stays hidden, a screen away shows.
func TestChatScrollDistance(t *testing.T) {
	scroll := ChatScroll{
		viewport:     ui.Rect{X: 240, Y: 88, W: 760, H: 505},
		viewportConv: 7,
		lastRow:      ui.Rect{Y: 450, H: 120},
		lastRowConv:  7,
	}
	if scroll.farFromEnd(7, 30, &ui.ListState{}) {
		t.Error("a row at the end counts as far")
	}
	scroll.lastRow.Y += 600
	if !scroll.farFromEnd(7, 30, &ui.ListState{}) {
		t.Error("more than the list's height below the end is not far")
	}
	if scroll.farFromEnd(8, 30, &ui.ListState{}) {
		t.Error("another conversation's measurements count")
	}
}

// The threshold keeps a margin on the side the offer is on, so the last pixels of a scroll cannot flicker it.
func TestChatScrollHysteresis(t *testing.T) {
	hidden := ChatScroll{viewport: ui.Rect{H: 505}}
	if hidden.beyond(520) {
		t.Error("the offer shows within the margin")
	}
	if !hidden.beyond(530) {
		t.Error("the offer does not show beyond the margin")
	}
	shown := ChatScroll{viewport: ui.Rect{H: 505}, shown: true}
	if !shown.beyond(490) {
		t.Error("the offer hides within the margin")
	}
	if shown.beyond(480) {
		t.Error("the offer stays beyond the margin")
	}
}

// An offer shown while the list could measure the end stays until it can do so again, even after the last row leaves the built rows. One shown by the row count hides by it again.
func TestChatScrollKeepsMeasuredOffer(t *testing.T) {
	scroll := ChatScroll{
		viewport:     ui.Rect{Y: 88, H: 505},
		viewportConv: 7,
		shown:        true,
		shownEnd:     true,
	}
	if !scroll.farFromEnd(7, 30, &ui.ListState{}) {
		t.Error("the offer hid while the end was out of the built rows")
	}
	scroll.shownEnd = false
	if scroll.farFromEnd(7, 30, &ui.ListState{}) {
		t.Error("the offer stayed without a measured end")
	}
}
