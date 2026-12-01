package app

import "github.com/egoist/mygo/ui"

// The chat column: one width and one gutter for the timeline, composer, chips and queue, so their edges line up.
const (
	chatColumnWidth float32 = 760
	chatGutter      float32 = 24
)

// The vertical space between rows: inside a block of activity, between prose and activity, and before the user's turn.
const (
	chatGapInline float32 = 16
	chatGapBlock  float32 = 24
	chatGapTurn   float32 = 32
)

// chatRowPad is the space a row's hit area adds above and below its text, and chatRowInset takes it back so rows keep the gaps.
const (
	chatRowPad   float32 = 6
	chatRowInset float32 = -6
)

// chatTail is the space the list keeps between its last row and the dock floating over it.
const chatTail float32 = 10

// chatFade is how far above the dock the timeline dims out, so content scrolling under it never shows a cut edge. It covers the tail, and stops below the lane.
const chatFade float32 = 16

// The lane below the timeline's last row keeps its height while empty, so the reply's status coming and going moves nothing, as opencode's status lane does. chatLanePad is how far below the last row the status sits.
const (
	chatLane    float32 = 32
	chatLanePad float32 = 10
)

// chatCopyGap is the space between a block of text and the copy control under it.
const chatCopyGap float32 = 6

// activityRow is the clickable line of a timeline row: it keeps its padding, and borrows it back from the gaps unless it sits inside an open group.
func activityRow(row ui.Element, nested bool) ui.Element {
	row.MinHeight(28).Padding(chatRowPad, 0)
	if !nested {
		row.Margin(chatRowInset, 0)
	}
	return row
}

// chatColumn draws content in the column the messages use: the gutter outside, the width inside, centered. Rows inside the message list are already in that column and only cap their width.
func chatColumn(c *ui.Context, top, bottom float32, children func()) {
	ui.Column(c).FillWidth().Padding(top, chatGutter, bottom, chatGutter).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(chatColumnWidth).AlignSelf(ui.Center).Children(children)
	})
}
