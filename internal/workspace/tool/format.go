package tool

import (
	"go/format"
	"strings"
)

// formatGoSource formats Go source the way gofmt does, keeping the file's line endings. Source that does not parse is returned unchanged, so an edit that leaves a file mid-thought still lands.
func formatGoSource(path, content string) string {
	if !strings.HasSuffix(strings.ToLower(path), ".go") {
		return content
	}
	crlf := strings.Contains(content, "\r\n")
	src := strings.ReplaceAll(content, "\r\n", "\n")
	formatted, err := format.Source([]byte(src))
	if err != nil {
		return content
	}
	out := string(formatted)
	if crlf {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	return out
}
