package tool

import (
	"fmt"
	"strings"
)

// diffMaxLines bounds the diff a tool records for the view.
const diffMaxLines = 200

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
		b.WriteString(prefix + text + "\n")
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
