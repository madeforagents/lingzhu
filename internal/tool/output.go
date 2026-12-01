package tool

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"lingzhu/internal/agent"
)

// Output limits keep one tool result from dominating the context window, the database and the timeline. The full text goes to a file the user can find.
const (
	maxOutputLines = 2000
	maxOutputBytes = 50 * 1024
	outputFileGlob = "tool-*.txt"
)

// SetOutputDir is where the runtime saves full outputs that do not fit inline. An empty directory keeps the preview but saves nothing.
func (r *Runtime) SetOutputDir(dir string) {
	r.outputDir = dir
	r.env.OutputDir = dir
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
	saved := ""
	if r.outputDir != "" {
		if path, err := saveOutput(r.outputDir, result.Output); err == nil {
			result.OutputPath = path
			saved = "full output saved to " + filepath.ToSlash(path)
		} else {
			saved = "full output could not be saved: " + err.Error()
		}
	} else {
		saved = "full output not saved"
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

// saveOutput writes the full text to a fresh file in dir.
func saveOutput(dir, text string) (string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(dir, "tool-*.txt")
	if err != nil {
		return "", err
	}
	path := file.Name()
	if _, err := file.WriteString(text); err != nil {
		file.Close()
		os.Remove(path)
		return "", err
	}
	if err := file.Close(); err != nil {
		os.Remove(path)
		return "", err
	}
	return path, nil
}

// CleanupOutput removes saved outputs older than maxAge.
func CleanupOutput(dir string, maxAge time.Duration) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-maxAge)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		matched, _ := filepath.Match(outputFileGlob, entry.Name())
		if !matched {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_ = os.Remove(filepath.Join(dir, entry.Name()))
	}
}
