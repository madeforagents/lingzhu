package job

import (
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
	line := "0123456789abcdef0123456789abcdef\n"
	text := ""
	for len(text) < previewBytes+64 {
		text += "\x1b[32m" + line + "\x1b[0m"
	}
	got := previewText(text)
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

// A long command's output keeps its end, and says where its start went.
func TestOutputKeepsTheEnd(t *testing.T) {
	out := newOutput(16)
	for i := 0; i < 10; i++ {
		if _, err := out.Write([]byte("0123456789")); err != nil {
			t.Fatal(err)
		}
	}
	got := out.String()
	if !strings.HasPrefix(got, "(earlier output dropped)\n") {
		t.Errorf("output %q does not say its start was dropped", got)
	}
	if tail := got[strings.IndexByte(got, '\n')+1:]; len(tail) != 16 || tail != "4567890123456789" {
		t.Errorf("output ends %q, want the last 16 bytes", tail)
	}
}

// An output shorter than the limit is kept whole.
func TestOutputKeepsShortText(t *testing.T) {
	out := newOutput(16)
	if _, err := out.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "hello" {
		t.Errorf("output %q", got)
	}
}
