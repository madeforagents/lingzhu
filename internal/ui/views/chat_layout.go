package views

import (
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The message column stays narrow for reading; the composer dock sits 12 DIP beyond each edge, as OpenCode's does.
const (
	ChatColumnWidth float32 = 744
	chatGutter      float32 = 24
	chatDockGutter  float32 = 12
	chatDockWidth   float32 = ChatColumnWidth + 2*(chatGutter-chatDockGutter)
)

// The vertical space between rows inside a block of activity.
const chatGapInline = viewmodel.GapInline

// ChatRowPad is the space a row's hit area adds above and below its text, and chatRowInset takes it back so rows keep the gaps.
const (
	ChatRowPad   float32 = 6
	chatRowInset float32 = -6
)

// The message list's padding, and where its content ends above its bottom edge.
const (
	chatListPadTop    float32 = 24
	chatListPadBottom float32 = 16
)

// userBubbleMax is the widest a user bubble grows, as OpenCode's 64ch bubble cap sits under its column width.
const userBubbleMax float32 = 570

// chatActivityHeight is the room an activity line takes in the list, after its hit area borrows back the row padding.
const chatActivityHeight float32 = 28 + 2*chatRowInset

// tailReserve keeps room for a call after a live reply's last text, so the call fills it instead of moving the text.
func tailReserve(tail viewmodel.Tail) float32 {
	if tail.Last && tail.Reserve {
		return viewmodel.GapBlock + chatActivityHeight
	}
	return 0
}

// activityRow is the clickable line of a timeline row: it keeps its padding, and borrows it back from the gaps unless it sits inside an open group. Its height is fixed, so a row takes the same room whatever its text shows.
func activityRow(row ui.Element, nested bool) ui.Element {
	row.Style(s.Height(28), s.Padding(ChatRowPad, 0))
	if !nested {
		row.Style(s.Margin(chatRowInset, 0))
	}
	return row
}

// detailsTopPadding restores the padding a top-level row borrows back, so its opened content sits as far from the header as a nested tool's.
func detailsTopPadding(nested bool) float32 {
	if nested {
		return ChatRowPad
	}
	return ChatRowPad - chatRowInset
}

// railColumn hangs opened content off the quiet rail that shows it belongs to the row above.
func railColumn(children func()) {
	ui.Column().
		Style(
			s.Width(s.Fill), s.Margin(0, 0, 0, 6), s.Padding(0, 0, 0, 10),
			s.BorderColor(s.Palette.Border), s.Gap(6), s.BorderWidth(0, 0, 0, 1),
		).
		Children(children)
}
