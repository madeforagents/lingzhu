package job

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A preview drops the terminal codes a command writes for color and cursor control.
func TestSanitizeOutput(t *testing.T) {
	in := "\x1b[32m\x1b[1mVITE\x1b[22m v6.4.6\x1b[39m\n\n\n\x1b]0;title\x07\x1b[2Kready\rnext\x00"
	want := "VITE v6.4.6\n\nready\nnext"
	if got := sanitizeOutput(in); got != want {
		t.Errorf("sanitized %q, want %q", got, want)
	}
}

// A preview of a long output starts on a line boundary rather than inside an escape code.
func TestPreviewCutsAtLineStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.log")
	line := "0123456789abcdef0123456789abcdef\n"
	text := ""
	for len(text) < previewBytes+64 {
		text += "\x1b[32m" + line + "\x1b[0m"
	}
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	got := preview(path)
	const prefix = "(output truncated)\n"
	if !strings.HasPrefix(got, prefix) {
		t.Fatalf("preview %q", got)
	}
	if rest := got[len(prefix):]; len(rest) == 0 || rest[0] == '\n' {
		t.Errorf("preview starts with a blank line: %q", rest)
	}
	if strings.Contains(got, "\x1b") || strings.Contains(got, "[32m") {
		t.Errorf("preview keeps escape codes: %q", got[:64])
	}
}
