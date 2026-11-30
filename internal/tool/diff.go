package tool

import (
	"fmt"
	"strings"
)

// diffMaxLines bounds the diff a tool records for the view.
const diffMaxLines = 200

// DiffLines splits a unified diff into the lines a view draws, without the
// file headers the row already names.
func DiffLines(diff string) []string {
	raw := strings.Split(strings.TrimRight(diff, "\n"), "\n")
	if len(raw) >= 2 && strings.HasPrefix(raw[0], "--- ") && strings.HasPrefix(raw[1], "+++ ") {
		raw = raw[2:]
	}
	if len(raw) > diffMaxLines {
		raw = append(raw[:diffMaxLines], "…")
	}
	return raw
}

// DiffStats reads a unified diff's path and counts its changed lines.
func DiffStats(diff string) (path string, additions, deletions int) {
	lines := strings.Split(strings.TrimRight(diff, "\n"), "\n")
	if len(lines) >= 2 && strings.HasPrefix(lines[0], "--- ") && strings.HasPrefix(lines[1], "+++ ") {
		if strings.HasPrefix(lines[0], "--- a/") {
			path = strings.TrimPrefix(lines[0], "--- a/")
		}
		lines = lines[2:]
	}
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, "+"):
			additions++
		case strings.HasPrefix(line, "-"):
			deletions++
		}
	}
	return path, additions, deletions
}

// UnifiedDiff makes a small unified diff of two texts, with enough context
// to show what changed.
func UnifiedDiff(path, before, after string) string {
	if before == after {
		return ""
	}
	oldLines := strings.Split(strings.ReplaceAll(before, "\r\n", "\n"), "\n")
	newLines := strings.Split(strings.ReplaceAll(after, "\r\n", "\n"), "\n")
	if len(oldLines) > 0 && oldLines[len(oldLines)-1] == "" {
		oldLines = oldLines[:len(oldLines)-1]
	}
	if len(newLines) > 0 && newLines[len(newLines)-1] == "" {
		newLines = newLines[:len(newLines)-1]
	}
	prefix := 0
	for prefix < len(oldLines) && prefix < len(newLines) && oldLines[prefix] == newLines[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(oldLines)-prefix && suffix < len(newLines)-prefix &&
		oldLines[len(oldLines)-1-suffix] == newLines[len(newLines)-1-suffix] {
		suffix++
	}
	start := prefix - 3
	if start < 0 {
		start = 0
	}
	endOld := len(oldLines) - suffix + 3
	if endOld > len(oldLines) {
		endOld = len(oldLines)
	}
	endNew := len(newLines) - suffix + 3
	if endNew > len(newLines) {
		endNew = len(newLines)
	}
	var b strings.Builder
	fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n", path, path)
	fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", start+1, endOld-start, start+1, endNew-start)
	lines := 0
	write := func(prefix string, text string) bool {
		if lines >= diffMaxLines {
			b.WriteString("… (diff truncated)\n")
			return false
		}
		b.WriteString(prefix)
		b.WriteString(text)
		b.WriteString("\n")
		lines++
		return true
	}
	for i := start; i < prefix; i++ {
		if !write(" ", oldLines[i]) {
			return b.String()
		}
	}
	for i := prefix; i < len(oldLines)-suffix; i++ {
		if !write("-", oldLines[i]) {
			return b.String()
		}
	}
	for i := prefix; i < len(newLines)-suffix; i++ {
		if !write("+", newLines[i]) {
			return b.String()
		}
	}
	for i := len(oldLines) - suffix; i < endOld; i++ {
		if !write(" ", oldLines[i]) {
			return b.String()
		}
	}
	return b.String()
}
