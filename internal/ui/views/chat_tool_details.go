package views

import (
	"path/filepath"
	"strconv"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/components"
	toolpkg "lingzhu/internal/workspace/tool"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// toolDetails hangs a call's output, diff or error under its row, along a quiet rail.
func toolDetails(host ChatHost, conv *agent.Conversation, m *agent.Message, part *agent.Part, summary, key string, nested bool) {
	ui.Column().Style(s.Width(s.Fill), s.Padding(detailsTopPadding(nested), 0, 6, 0)).Children(func() {
		ui.Column().
			Style(
				s.Width(s.Fill), s.Margin(0, 0, 0, 6), s.Padding(0, 0, 0, 10),
				s.BorderColor(s.Palette.Border), s.Gap(6), s.BorderWidth(0, 0, 0, 1),
			).
			Children(func() {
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

// toolDiff shows a file's change: its path and line counts, then the diff.
func toolDiff(host ChatHost, conv *agent.Conversation, m *agent.Message, part *agent.Part, summary string) {
	path, additions, deletions := toolpkg.DiffStats(part.Diff)
	if path == "" {
		path = summary
	}
	directory := strings.ReplaceAll(filepath.Dir(path), "\\", "/")
	components.Panel(func() {
		ui.Row().Style(s.Align(s.Center)).Children(func() {
			ui.Row().Style(s.Gap(0), s.Shrink(1)).Children(func() {
				if directory != "" && directory != "." {
					ui.Text(directory+"/").Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(1))
				}
				ui.Text(filepath.Base(path)).Style(s.FontSize(12), s.FontWeight(530), s.MaxLines(1))
			})
			ui.Spacer()
			ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
				if additions > 0 {
					ui.Text("+"+strconv.Itoa(additions)).Style(s.FontSize(11), s.TextColor(s.Palette.Success))
				}
				if deletions > 0 {
					ui.Text("−"+strconv.Itoa(deletions)).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
				}
			})
		})
		if part.Status == agent.PartDone {
			ui.Row().Style(s.Justify(s.End)).Children(func() {
				button := ui.ButtonBase().
					Style(s.Height(24), s.Padding(0, 8), s.Radius(6), s.Hover(s.Background(s.Palette.SurfaceHover))).
					Label(host.Text().UndoFromHere()).
					Tooltip(host.Text().UndoFromHere())
				button.OnClick(func() { host.UndoFrom(conv, m.ID) })
				button.Children(func() {
					ui.Text(host.Text().UndoFromHere()).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
			})
		}
		ui.ScrollView().Style(s.MaxHeight(320)).Children(func() {
			ui.Column().Style(s.Gap(1)).Children(func() {
				for _, line := range toolpkg.DiffLines(part.Diff) {
					color := s.Palette.TextMuted
					switch {
					case strings.HasPrefix(line, "@@"):
					case strings.HasPrefix(line, "+"):
						color = s.Palette.Success
					case strings.HasPrefix(line, "-"):
						color = s.Palette.Danger
					}
					ui.Text(line).Style(s.Font("monospace"), s.FontSize(12), s.TextColor(color), s.MaxLines(1)).Selectable()
				}
			})
		})
	})
}
