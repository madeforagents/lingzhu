package views

import (
	"path/filepath"
	"strconv"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"
	toolpkg "lingzhu/internal/workspace/tool"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toolDetails hangs a call's output, diff or error under its row, along a quiet rail.
func toolDetails(host ChatHost, conv *agent.Conversation, m *agent.Message, part *agent.Part, summary, key string, nested bool) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(detailsTopPadding(nested), 0, 6, 0)).Children(func() {
		railColumn(func() {
			switch {
			case part.Error != "":
				toolError(part)
			case part.Diff != "":
				toolDiff(host, conv, m, part, summary)
			case part.Output != "":
				toolOutput(host, part, key)
			}
		})
	})
}

// toolDiff shows a file's change as OpenCode's file card: its path and line counts, then the diff with the numbers its lines had and have.
func toolDiff(host ChatHost, conv *agent.Conversation, m *agent.Message, part *agent.Part, summary string) {
	path, additions, deletions := toolpkg.DiffStats(part.Diff)
	if path == "" {
		path = summary
	}
	directory := strings.ReplaceAll(filepath.Dir(path), "\\", "/")
	ui.Column().
		Style(
			s.Width(s.Fill), s.Radius(8), s.Overflow(s.Clip),
			s.Background(components.PanelColor()), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		).
		Children(func() {
			ui.Row().Style(s.Height(32), s.Padding(0, 8, 0, 12), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Gap(0), s.Shrink(1)).Children(func() {
					if directory != "" && directory != "." {
						ui.Text(directory+"/").Style(s.FontSize(13), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
					}
					ui.Text(filepath.Base(path)).Style(s.FontSize(13), s.FontWeight(530), s.MaxLines(1))
				})
				ui.Spacer()
				if additions > 0 {
					ui.Text("+"+strconv.Itoa(additions)).Style(s.FontSize(11), s.TextColor(s.Palette.Success), s.NoShrink(true))
				}
				if deletions > 0 {
					ui.Text("−"+strconv.Itoa(deletions)).Style(s.FontSize(11), s.TextColor(s.Palette.Danger), s.NoShrink(true))
				}
				if part.Status == agent.PartDone {
					components.IconButton(components.IconButtonProps{
						Icon:    "undo-2",
						Label:   host.Text().UndoFromHere(),
						Size:    24,
						OnClick: func() { host.UndoFrom(conv, m.ID) },
					})
				}
			})
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
			ui.ScrollView().Style(s.MaxHeight(320)).Children(func() {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					for _, row := range viewmodel.DiffRows(part.Diff) {
						diffLine(row)
					}
				})
			})
		})
}

// diffLine draws one line of a diff: a change bar, the numbers it had and has, and its text on the tint its kind takes.
func diffLine(row viewmodel.DiffRow) {
	if row.Kind == viewmodel.DiffHunk {
		ui.Row().Style(s.Width(s.Fill), s.Height(24), s.Padding(0, 12), s.Align(s.Center), s.Background(s.Palette.Text.Alpha(0.03))).Children(func() {
			ui.Text(row.Text).Style(s.Font("monospace"), s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
		})
		return
	}
	tint, bar, number := s.Transparent, s.Transparent, s.Palette.TextMuted
	switch row.Kind {
	case viewmodel.DiffAdd:
		tint, bar, number = s.Palette.Success.Alpha(0.10), s.Palette.Success, s.Palette.Success
	case viewmodel.DiffDelete:
		tint, bar, number = s.Palette.Danger.Alpha(0.10), s.Palette.Danger, s.Palette.Danger
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(24), s.Background(tint)).Children(func() {
		ui.Box().Style(s.Width(2), s.Height(s.Fill), s.Background(bar))
		ui.Text(lineNumber(row.Old)).Style(diffNumberStyle(number))
		ui.Text(lineNumber(row.New)).Style(diffNumberStyle(number))
		ui.Text(row.Text).Style(s.Font("monospace"), s.FontSize(13), s.MaxLines(1), s.NoShrink(true)).Selectable()
	})
}

// diffNumberStyle places a line number in the gutter.
func diffNumberStyle(ink s.Color) s.Attr {
	return s.Of(
		s.Width(36), s.Padding(0, 8, 0, 0), s.TextAlign(s.End), s.NoShrink(true),
		s.Font("monospace"), s.FontSize(11), s.TextColor(ink),
	)
}

// lineNumber shows a line's number, or nothing where it has none.
func lineNumber(number int) string {
	if number == 0 {
		return ""
	}
	return strconv.Itoa(number)
}
