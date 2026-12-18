package views

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"lingzhu/internal/locales"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/ui/viewmodel"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/egoist/mygo/ui/syntax"
)

// isFileTool reports whether a call changes files and draws as a file card.
func isFileTool(name string) bool {
	switch name {
	case "edit", "write", "patch", "apply_patch", "multiedit":
		return true
	}
	return false
}

// fileToolCards draws a file-changing call's changes as accordion cards, or falls back to its row.
func fileToolCards(host ChatHost, convID uint64, m *viewmodel.Message, part *viewmodel.Part, index int, nested bool) {
	if part.Status == viewmodel.PartError || part.Error != "" || part.Diff == "" {
		toolRow(host, convID, m, part, index, nested)
		return
	}
	changes := viewmodel.ParseFileChanges(part.Tool, part.Input, part.Diff, part.Output)
	if len(changes) == 0 {
		toolRow(host, convID, m, part, index, nested)
		return
	}
	base := viewmodel.PartKey(convID, viewmodel.PartRef{Message: m, Index: index, Part: part})
	for i, change := range changes {
		fileCard(host, convID, m, part, change, fmt.Sprintf("%s:file:%d", base, i))
	}
}

// fileRow draws a separate file-activity row as its file cards.
func fileRow(host ChatHost, convID uint64, parts []viewmodel.PartRef) {
	ui.Column().
		Style(s.Width(s.Fill), s.MaxWidth(ChatColumnWidth), s.AlignSelf(s.Center), s.NoShrink(true), s.Gap(6)).
		Children(func() {
			for _, part := range parts {
				switch {
				case part.Part.Type == viewmodel.PartReasoning:
					reasoningRow(host, convID, part.Message, part.Part, part.Index, false)
				case part.Part.Type == viewmodel.PartTool && isFileTool(part.Part.Tool):
					fileToolCards(host, convID, part.Message, part.Part, part.Index, false)
				default:
					toolRow(host, convID, part.Message, part.Part, part.Index, false)
				}
			}
		})
}

// fileCard draws one changed file as OpenCode's file accordion card: a path row opening to its diff.
func fileCard(host ChatHost, convID uint64, m *viewmodel.Message, part *viewmodel.Part, change viewmodel.FileChange, key string) {
	text := host.Text()
	open := host.OpenPart(key)
	hovered := ui.NewSignal(false)
	rows := viewmodel.DiffRows(change.Diff)
	oldWords, newWords := pairedWords(rows)
	colors := components.CodeColors()
	lang := syntax.LanguageFor(change.Path)
	tokens := make([][]syntax.Token, len(rows))
	if lang != nil && lang.Tokenizer != nil {
		var state uint64
		for i, row := range rows {
			if row.Kind == viewmodel.DiffHunk {
				state = 0
				continue
			}
			toks, next := lang.Tokenizer.Tokenize(row.Text, state, nil)
			state = next
			tokens[i] = toks
		}
	}

	ui.Column().
		Key(key).
		Style(
			s.Width(s.Fill), s.NoShrink(true), s.Radius(8), s.Overflow(s.Clip),
			s.Background(components.PanelColor()), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		).
		Children(func() {
			disclosure := ui.CollapsibleBase(open)
			ui.Row().Style(s.Width(s.Fill), s.Height(32), s.Align(s.Center)).OnHover(hovered.Set).Children(func() {
				trigger := disclosure.Trigger.
					Style(s.Grow(1), s.Height(32), s.Padding(0, 8, 0, 12), s.Gap(8), s.Align(s.Center)).
					OnHover(hovered.Set)
				trigger.Label(change.Path)
				trigger.Children(func() {
					components.Icon(fileIcon(change)).
						Style(s.NoShrink(true), s.TextColor(s.Palette.Text))
					dir, name := splitFilePath(change.Path)
					ui.Spans(func() []ui.Span {
						var spans []ui.Span
						if dir != "" {
							spans = append(spans, ui.Span{Text: dir + "/", Style: s.TextColor(s.Palette.TextMuted)})
						}
						spans = append(spans, ui.Span{Text: name, Style: s.TextColor(s.Palette.Text)})
						return spans
					}).
						Style(
							s.FontSize(13), s.FontWeight(440), s.MaxLines(1),
							s.Grow(1), s.MinWidth(0), s.Shrink(1),
						)
					fileChangeBadge(text, change)
					toolArrow(open, hovered)
				})
				if part.Status == viewmodel.PartDone {
					components.IconButton(components.IconButtonProps{
						Icon:    "undo-2",
						Label:   text.UndoFromHere(),
						Size:    24,
						OnClick: func() { host.UndoFrom(convID, m.ID) },
					})
				}
			})
			ui.Show(open, func() {
				ui.Column().
					Style(s.Width(s.Fill), s.Background(components.LayerColor())).
					Children(func() {
						ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
						ui.ScrollView().Style(s.MaxHeight(320)).Children(func() {
							ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
								renderRow := func(i int) {
									row := rows[i]
									switch row.Kind {
									case viewmodel.DiffHunk:
										fileDiffSeparator()
									case viewmodel.DiffAdd:
										fileDiffLine(row, change.Kind == viewmodel.FileCreated, true, newWords[i], tokens[i], colors, s.Palette.Text, s.Palette.Success)
									case viewmodel.DiffDelete:
										fileDiffLine(row, false, false, oldWords[i], tokens[i], colors, s.Palette.Text, s.Palette.Danger)
									default:
										fileDiffLine(row, false, false, nil, tokens[i], colors, s.Palette.TextMuted, s.Palette.TextMuted)
									}
								}
								folds := diffContextFolds(rows)
								for i := 0; i < len(rows); {
									run, ok := folds[i]
									if !ok {
										renderRow(i)
										i++
										continue
									}
									renderRow(i)
									renderRow(i + 1)
									hidden := run - 4
									runStart, runLen := i, run
									gapOpen := host.OpenPart(key + ":gap:" + strconv.Itoa(i))
									fileDiffGap(text.DiffUnchangedLines(hidden), gapOpen)
									ui.Show(gapOpen, func() {
										for j := runStart + 2; j < runStart+runLen-2; j++ {
											renderRow(j)
										}
									})
									renderRow(i + run - 2)
									renderRow(i + run - 1)
									i += run
								}
							})
						})
					})
			})
		})
}

// fileChangeBadge says whether a file was created or deleted, or counts changed lines.
func fileChangeBadge(text locales.Messages, change viewmodel.FileChange) {
	switch change.Kind {
	case viewmodel.FileCreated:
		ui.Text(text.ToolFileCreated()).
			Style(s.FontSize(13), s.FontWeight(530), s.TextColor(s.Palette.Success), s.NoShrink(true))
		return
	case viewmodel.FileDeleted:
		ui.Text(text.ToolFileDeleted()).
			Style(s.FontSize(13), s.FontWeight(530), s.TextColor(s.Palette.Danger), s.NoShrink(true))
		return
	}
	ui.Row().Style(s.Gap(8), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		if change.Additions > 0 {
			ui.Text("+"+strconv.Itoa(change.Additions)).
				Style(s.Font("monospace"), s.FontSize(12), s.TextColor(s.Palette.Success), s.NoShrink(true))
		}
		if change.Deletions > 0 {
			ui.Text("−"+strconv.Itoa(change.Deletions)).
				Style(s.Font("monospace"), s.FontSize(12), s.TextColor(s.Palette.Danger), s.NoShrink(true))
		}
	})
}

// fileIcon picks a glyph for a changed file from its kind and extension.
func fileIcon(change viewmodel.FileChange) string {
	switch change.Kind {
	case viewmodel.FileDeleted:
		return "file-x"
	case viewmodel.FileCreated:
		return "file-plus"
	}
	ext := strings.ToLower(filepath.Ext(change.Path))
	switch ext {
	case ".json":
		return "file-json"
	case ".go", ".js", ".mjs", ".cjs", ".ts", ".tsx", ".jsx", ".rs", ".py", ".rb", ".java", ".kt", ".swift", ".c", ".h", ".cpp", ".hpp", ".cs", ".php", ".html", ".css", ".scss", ".vue", ".svelte":
		return "file-code"
	case ".sh", ".ps1", ".bat", ".cmd", ".zsh", ".bash":
		return "file-terminal"
	}
	return "file-text"
}

// splitFilePath splits a path into its directory and file name.
func splitFilePath(path string) (string, string) {
	normalized := strings.ReplaceAll(path, "\\", "/")
	at := strings.LastIndex(normalized, "/")
	if at < 0 {
		return "", normalized
	}
	if at == len(normalized)-1 {
		return normalized[:at], normalized[at+1:]
	}
	return normalized[:at], normalized[at+1:]
}

// fileDiffSeparator draws a quiet row where a hunk begins.
func fileDiffSeparator() {
	ui.Box().
		Style(s.Width(s.Fill), s.Height(24), s.Background(s.Palette.Text.Alpha(0.025)))
}

// diffContextFolds maps the start of each long unchanged run to its length.
func diffContextFolds(rows []viewmodel.DiffRow) map[int]int {
	folds := map[int]int{}
	for i := 0; i < len(rows); {
		if rows[i].Kind != viewmodel.DiffContext {
			i++
			continue
		}
		start := i
		for i < len(rows) && rows[i].Kind == viewmodel.DiffContext {
			i++
		}
		if run := i - start; run > 8 {
			folds[start] = run
		}
	}
	return folds
}

// fileDiffGap draws a clickable row that reveals the folded unchanged lines.
func fileDiffGap(label string, open *ui.Signal[bool]) {
	button := ui.ButtonBase().
		Style(
			s.Width(s.Fill), s.Height(24), s.Padding(0, 12), s.Align(s.Center), s.NoShrink(true),
			s.Background(s.Palette.Text.Alpha(0.025)), s.Hover(s.Background(s.Palette.Text.Alpha(0.05))),
		).
		Label(label)
	button.OnClick(func() { open.Set(!open.Peek()) })
	button.Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true))
	})
}

// pairedWords matches each deleted line with the added line opposite it for word-level highlighting.
func pairedWords(rows []viewmodel.DiffRow) (map[int][]viewmodel.TextPart, map[int][]viewmodel.TextPart) {
	oldParts := map[int][]viewmodel.TextPart{}
	newParts := map[int][]viewmodel.TextPart{}
	for i := 0; i < len(rows); {
		if rows[i].Kind != viewmodel.DiffDelete {
			i++
			continue
		}
		delStart := i
		for i < len(rows) && rows[i].Kind == viewmodel.DiffDelete {
			i++
		}
		delEnd := i
		addStart := i
		for i < len(rows) && rows[i].Kind == viewmodel.DiffAdd {
			i++
		}
		addEnd := i
		for k := 0; k < delEnd-delStart && k < addEnd-addStart; k++ {
			oldP, newP := viewmodel.WordDiff(rows[delStart+k].Text, rows[addStart+k].Text)
			oldParts[delStart+k] = oldP
			newParts[addStart+k] = newP
		}
	}
	return oldParts, newParts
}

// fileDiffLine draws one line of a diff with a change bar, one line number and syntax and word highlighting.
func fileDiffLine(row viewmodel.DiffRow, plainAdd bool, added bool, words []viewmodel.TextPart, tokens []syntax.Token, colors *markdown.CodeColors, ink s.Color, accent s.Color) {
	tint := s.Transparent
	bar := s.Transparent
	numberInk := s.Palette.TextMuted
	wordBg := accent.Alpha(0.22)
	baseInk := ink
	switch row.Kind {
	case viewmodel.DiffAdd:
		if !plainAdd {
			tint = accent.Alpha(0.10)
			bar = accent
			numberInk = accent
		} else {
			baseInk = s.Palette.TextMuted
		}
	case viewmodel.DiffDelete:
		tint = accent.Alpha(0.10)
		bar = accent
		numberInk = accent
	}
	if added && plainAdd {
		numberInk = s.Palette.TextMuted
	}
	number := row.New
	if row.Kind == viewmodel.DiffDelete {
		number = row.Old
	}
	lineNumber := ""
	if number > 0 {
		lineNumber = strconv.Itoa(number)
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(24), s.Background(tint), s.Align(s.Center)).Children(func() {
		ui.Box().Style(s.Width(2), s.Height(s.Fill), s.Background(bar), s.NoShrink(true))
		ui.Text(lineNumber).
			Style(
				s.Width(36), s.Padding(0, 8, 0, 0), s.TextAlign(s.End), s.NoShrink(true),
				s.Font("monospace"), s.FontSize(11), s.TextColor(numberInk),
			)
		spans := diffCodeSpans(row.Text, words, tokens, colors, baseInk, wordBg)
		ui.Spans(spans).
			Style(
				s.Font("monospace"), s.FontSize(13), s.MaxLines(1), s.NoShrink(true),
				s.Padding(0, 0, 0, 8),
			).
			Selectable()
	})
}

// diffCodeSpans combines syntax token colors with word-change backgrounds.
func diffCodeSpans(line string, words []viewmodel.TextPart, tokens []syntax.Token, colors *markdown.CodeColors, base s.Color, wordBg s.Color) []ui.Span {
	changed := make([]bool, len(line))
	if len(words) > 0 {
		offset := 0
		for _, part := range words {
			end := min(offset+len(part.Text), len(line))
			if part.Changed {
				for k := offset; k < end; k++ {
					changed[k] = true
				}
			}
			offset = end
		}
	}
	if len(line) == 0 {
		return nil
	}
	if len(tokens) == 0 {
		if len(words) == 0 {
			return []ui.Span{{Text: line, Style: s.TextColor(base)}}
		}
		var spans []ui.Span
		for _, part := range words {
			if part.Text == "" {
				continue
			}
			style := s.Of(s.TextColor(base))
			if part.Changed {
				style = s.Of(style, s.Background(wordBg))
			}
			spans = append(spans, ui.Span{Text: part.Text, Style: style})
		}
		return spans
	}
	colorOf := func(kind syntax.TokenKind) (s.Color, bool, bool) {
		token := colors.Tokens[kind]
		col := token.Color
		if !col.IsSet() {
			col = base
		}
		return col, token.Bold, token.Italic
	}
	appendRun := func(spans *[]ui.Span, text string, style s.Attr, isChanged bool) {
		if text == "" {
			return
		}
		if isChanged {
			style = s.Of(style, s.Background(wordBg))
		}
		*spans = append(*spans, ui.Span{Text: text, Style: style})
	}
	var spans []ui.Span
	pos := 0
	for _, token := range tokens {
		end := min(token.End, len(line))
		if end <= pos {
			continue
		}
		col, bold, italic := colorOf(token.Kind)
		style := s.Of(s.TextColor(col))
		if bold {
			style = s.Of(style, s.FontWeight(600))
		}
		if italic {
			style = s.Of(style, s.Italic(true))
		}
		start := pos
		for start < end {
			state := changed[start]
			stop := start + 1
			for stop < end && changed[stop] == state {
				stop++
			}
			appendRun(&spans, line[start:stop], style, state)
			start = stop
		}
		pos = end
	}
	if pos < len(line) {
		start := pos
		for start < len(line) {
			state := changed[start]
			stop := start + 1
			for stop < len(line) && changed[stop] == state {
				stop++
			}
			appendRun(&spans, line[start:stop], s.Of(s.TextColor(base)), state)
			start = stop
		}
	}
	return spans
}
