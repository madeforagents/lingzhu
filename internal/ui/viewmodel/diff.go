package viewmodel

import (
	"strconv"
	"strings"

	toolpkg "lingzhu/internal/workspace/tool"
)

// DiffKind says what a line of a unified diff is.
type DiffKind uint8

const (
	DiffContext DiffKind = iota
	DiffAdd
	DiffDelete
	DiffHunk
)

// DiffRow is one line of a unified diff: what kind of line it is, the numbers it had and has, and its text without the mark.
type DiffRow struct {
	Kind     DiffKind
	Old, New int
	Text     string
}

// DiffRows reads a unified diff into the lines a view draws, with the numbers each line had and has.
func DiffRows(diff string) []DiffRow {
	lines := toolpkg.DiffLines(diff)
	rows := make([]DiffRow, 0, len(lines))
	oldNo, newNo := 0, 0
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "@@"), strings.HasPrefix(line, "…"), strings.HasPrefix(line, `\`):
			if strings.HasPrefix(line, "@@") {
				oldNo, newNo = hunkNumbers(line)
			}
			rows = append(rows, DiffRow{Kind: DiffHunk, Text: line})
		case strings.HasPrefix(line, "+"):
			rows = append(rows, DiffRow{Kind: DiffAdd, New: newNo, Text: line[1:]})
			newNo++
		case strings.HasPrefix(line, "-"):
			rows = append(rows, DiffRow{Kind: DiffDelete, Old: oldNo, Text: line[1:]})
			oldNo++
		default:
			rows = append(rows, DiffRow{Kind: DiffContext, Old: oldNo, New: newNo, Text: strings.TrimPrefix(line, " ")})
			oldNo++
			newNo++
		}
	}
	return rows
}

// hunkNumbers reads the first line numbers a hunk header names, as @@ -12,4 +12,6 @@ does.
func hunkNumbers(header string) (old, new int) {
	fields := strings.Fields(header)
	if len(fields) < 3 {
		return 0, 0
	}
	return leadingNumber(strings.TrimPrefix(fields[1], "-")), leadingNumber(strings.TrimPrefix(fields[2], "+"))
}

// leadingNumber reads the number a field starts with.
func leadingNumber(field string) int {
	if cut := strings.IndexAny(field, ", "); cut >= 0 {
		field = field[:cut]
	}
	number, err := strconv.Atoi(field)
	if err != nil {
		return 0
	}
	return number
}
