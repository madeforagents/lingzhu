package views

import (
	"github.com/egoist/mygo/ui"
)

// ChatScroll holds the previous frame's list end so the jump offer stays steady as rows rebuild.
type ChatScroll struct {
	viewport     ui.Rect
	viewportConv uint64
	lastRow      ui.Rect
	lastRowConv  uint64
	screenRows   int
	screenConv   uint64
	shown        bool
	shownEnd     bool
}

// jumpHysteresis keeps the offer from changing at the threshold's last pixels.
const jumpHysteresis float32 = 24

// LastBox is the last row's measured box, which the layout tests read.
func (s ChatScroll) LastBox() ui.Rect {
	return s.lastRow
}

// endDistance is how far the conversation's end is below the visible content, in DIPs.
func (s ChatScroll) endDistance() (float32, bool) {
	if s.viewport.H <= 0 || s.lastRowConv == 0 || s.lastRowConv != s.viewportConv {
		return 0, false
	}
	bottom := s.viewport.Y + s.viewport.H
	return s.lastRow.Y + s.lastRow.H - bottom, true
}

// beyond reports whether distance is far enough, with a margin for the offer's state.
func (s ChatScroll) beyond(distance float32) bool {
	limit := max(400, s.viewport.H)
	if s.shown {
		return distance > limit-jumpHysteresis
	}
	return distance > limit+jumpHysteresis
}

// farFromEnd reports whether the end is more than max(400, list height) below, keeping a measured offer across list rebuilds.
func (s ChatScroll) farFromEnd(convID uint64, rows int, list *ui.ListState) bool {
	if s.viewportConv != convID || s.viewport.H <= 0 {
		return false
	}
	if distance, ok := s.endDistance(); ok {
		return s.beyond(distance)
	}
	if s.shown && s.shownEnd {
		return true
	}
	first, last := list.Visible()
	if last < first {
		return false
	}
	screen := last - first + 1
	if s.screenConv == convID && s.screenRows > 0 {
		screen = s.screenRows
	}
	if s.shown {
		return rows-1-last >= screen-1
	}
	return rows-1-last >= screen+1
}

// measureLastRow records the last row and says whether the frame should rebuild for the offer.
func (s *ChatScroll) measureLastRow(convID uint64, r ui.Rect, atEnd bool) bool {
	s.lastRow, s.lastRowConv = r, convID
	if s.viewportConv != convID {
		return false
	}
	distance, ok := s.endDistance()
	if !ok {
		return false
	}
	should := !atEnd && s.beyond(distance)
	return should != s.shown
}
