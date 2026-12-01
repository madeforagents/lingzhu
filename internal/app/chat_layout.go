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
const chatTail float32 = 16

// chatFade is how far above the dock the timeline dims out, so content scrolling under it never shows a cut edge.
const chatFade float32 = 36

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
