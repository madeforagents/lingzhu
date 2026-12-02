package views

import (
	"path/filepath"
	"strconv"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/components"
	toolpkg "lingzhu/internal/workspace/tool"

	"github.com/egoist/mygo/ui"
)

// toolDetails hangs a call's output, diff or error under its row, along a quiet rail.
func toolDetails(c *ui.Context, host ChatHost, part *agent.Part, summary, key string, nested bool) {
	t := c.Theme()
	ui.Column(c).FillWidth().Padding(detailsTopPadding(nested), 0, 6, 0).Children(func() {
		ui.Column(c).FillWidth().
			Margin(0, 0, 0, 6).
			Padding(0, 0, 0, 10).
			BorderWidth(0, 0, 0, 1).
			BorderColor(t.Border).
			Gap(6).
			Children(func() {
				switch {
				case part.Error != "":
					toolError(c, host, part)
				case part.Diff != "":
					toolDiff(c, host, part, summary)
				case part.Output != "":
					toolOutput(c, host, part, key)
				}
			})
	})
}

// toolDiff shows a file's change: its path and line counts, then the diff.
func toolDiff(c *ui.Context, host ChatHost, part *agent.Part, summary string) {
	t := c.Theme()
	path, additions, deletions := toolpkg.DiffStats(part.Diff)
	if path == "" {
		path = summary
	}
	directory := strings.ReplaceAll(filepath.Dir(path), "\\", "/")
	components.Panel(c, func() {
		ui.Row(c).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Gap(0).Shrink(1).Children(func() {
				if directory != "" && directory != "." {
					ui.Text(c, directory+"/").FontSize(11).TextColor(t.TextMuted).MaxLines(1)
				}
				ui.Text(c, filepath.Base(path)).FontSize(12).FontWeight(530).MaxLines(1)
			})
			ui.Spacer(c)
			ui.Row(c).Gap(4).Shrink(0).Children(func() {
				if additions > 0 {
					ui.Text(c, "+"+strconv.Itoa(additions)).FontSize(11).TextColor(t.Success)
				}
				if deletions > 0 {
					ui.Text(c, "−"+strconv.Itoa(deletions)).FontSize(11).TextColor(t.Danger)
				}
			})
		})
		ui.Scroll(c).MaxHeight(320).Children(func() {
			ui.Column(c).Gap(1).Children(func() {
				for _, line := range toolpkg.DiffLines(part.Diff) {
					color := t.TextMuted
					switch {
					case strings.HasPrefix(line, "@@"):
					case strings.HasPrefix(line, "+"):
						color = t.Success
					case strings.HasPrefix(line, "-"):
						color = t.Danger
					}
					ui.Text(c, line).Font("monospace").FontSize(12).TextColor(color).MaxLines(1).Selectable()
				}
			})
		})
	})
}
