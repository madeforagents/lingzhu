package views

import (
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

// The message column stays narrow for reading; the composer dock sits 12 DIP beyond each edge, as OpenCode's does.
const (
	ChatColumnWidth float32 = 760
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
	chatListPadBottom float32 = 6
)

// chatTail is the space the list keeps between its last row and the dock floating over it.
const chatTail float32 = 10

// chatFadeHeight is how far above the dock the timeline dims out, so content scrolling under it never shows a cut edge.
const chatFadeHeight float32 = 16

// The lane below the timeline's last row keeps its height while empty, so the reply's status coming and going moves nothing.
const (
	ChatLane    float32 = 32
	chatLanePad float32 = 16
)

// chatCopyGap is the space between a block of text and the copy control under it.
const chatCopyGap float32 = 6

// chatActivityHeight is the room an activity line takes in the list, after its hit area borrows back the row padding.
const chatActivityHeight float32 = 28 + 2*chatRowInset

// holdPlaceOnChange keeps the list anchored for the layout that opens or closes a disclosure.
func holdPlaceOnChange(host ChatHost, convID uint64, trigger ui.Element) {
	if trigger.Changed() {
		host.HoldPlace(convID)
	}
}

// activityRow is the clickable line of a timeline row: it keeps its padding, and borrows it back from the gaps unless it sits inside an open group.
func activityRow(row ui.Element, nested bool) ui.Element {
	row.MinHeight(28).Padding(ChatRowPad, 0)
	if !nested {
		row.Margin(chatRowInset, 0)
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

// dockColumn draws the composer and its cards slightly wider than the message column.
func dockColumn(c *ui.Context, top, bottom float32, children func()) {
	ui.Column(c).FillWidth().Padding(top, chatDockGutter, bottom, chatDockGutter).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(chatDockWidth).AlignSelf(ui.Center).Children(children)
	})
}
