package tool

import (
	"fmt"
	"strings"
	"unicode/utf8"

	"lingzhu/internal/assistant/agent"
)

// Output limits keep one tool result from dominating the context window, the database and the timeline. The full text is kept by the app, under an id.
const (
	maxOutputLines = 2000
	maxOutputBytes = 50 * 1024
)

// SetOutputSaver is how the runtime keeps full outputs that do not fit inline: it returns the id the text was kept under. Without it the preview is all that is kept.
func (r *Runtime) SetOutputSaver(save func(text string) (string, error)) {
	r.saveOutput = save
}

// clip trims a result to the inline limits and saves its full text.
func (r *Runtime) clip(result agent.ToolResult) agent.ToolResult {
	if result.Output == "" {
		return result
	}
	body, tail := splitShellTail(result.Output)
	if body == "" {
		return result
	}
	totalLines := countLines(body)
	if totalLines <= maxOutputLines && len(result.Output) <= maxOutputBytes {
		return result
	}
	preview, shownLines := clipText(body, maxOutputLines, maxOutputBytes)
	saved := "full output not kept"
	if r.saveOutput != nil {
		if id, err := r.saveOutput(result.Output); err == nil {
			result.OutputID = id
			saved = "full output kept; narrow the output to read more"
		} else {
			saved = "full output could not be kept: " + err.Error()
		}
	}
	var b strings.Builder
	b.WriteString(strings.TrimRight(preview, "\r\n"))
	fmt.Fprintf(&b, "\n(output truncated: showing lines 1-%d of %d; %s)", shownLines, totalLines, saved)
	if tail != "" {
		b.WriteString("\n")
		b.WriteString(tail)
	}
	result.Output = b.String()
	result.Truncated = true
	return result
}

// splitShellTail keeps the shell exit or timeout marker after the cut, so a truncated command still says how it ended.
func splitShellTail(text string) (body, tail string) {
	trimmed := strings.TrimRight(text, "\r\n")
	start := strings.LastIndexByte(trimmed, '\n') + 1
	last := trimmed[start:]
	if !strings.HasPrefix(last, shellExitMarker) && !strings.HasPrefix(last, shellTimeoutMarker) {
		return text, ""
	}
	return text[:start], last
}

// clipText returns the longest start of text within the line and byte limits, without cutting a character in half.
func clipText(text string, maxLines, maxBytes int) (string, int) {
	if maxLines <= 0 || maxBytes <= 0 {
		return "", 0
	}
	lines := 0
	end := 0
	for end < len(text) && lines < maxLines {
		next := strings.IndexByte(text[end:], '\n')
		lineEnd := len(text)
		if next >= 0 {
			lineEnd = end + next
		}
		if lineEnd > maxBytes {
			cut := byteBoundary(text, maxBytes)
			if cut > end {
				lines++
			}
			return text[:cut], lines
		}
		if next >= 0 {
			end = lineEnd + 1
		} else {
			end = lineEnd
		}
		lines++
	}
	return text[:end], lines
}

// byteBoundary backs a byte cut up to the start of a character.
func byteBoundary(text string, limit int) int {
	if limit >= len(text) {
		return len(text)
	}
	for limit > 0 && !utf8.RuneStart(text[limit]) {
		limit--
	}
	return limit
}

// countLines counts a text's lines, not counting an empty line after a final line break.
func countLines(text string) int {
	if text == "" {
		return 0
	}
	count := 1
	for i := 0; i < len(text)-1; i++ {
		if text[i] == '\n' {
			count++
		}
	}
	return count
}
