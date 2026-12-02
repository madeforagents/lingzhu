package job

import (
	"strings"
	"sync"
)

// maxOutputBytes is how much of a background command's output is kept: the end, where a command says why it failed.
const maxOutputBytes = 1 << 20

// Output keeps the end of a command's output, up to a limit, and notes what it dropped from the start.
type Output struct {
	mu      sync.Mutex
	buf     []byte
	limit   int
	dropped bool
}

// newOutput makes a buffer that keeps the last limit bytes.
func newOutput(limit int) *Output {
	return &Output{limit: limit}
}

// Write keeps what of p fits, dropping the oldest output once the buffer holds twice its limit.
func (o *Output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.buf = append(o.buf, p...)
	if len(o.buf) > 2*o.limit {
		cut := len(o.buf) - o.limit
		copy(o.buf, o.buf[cut:])
		o.buf = o.buf[:o.limit]
		o.dropped = true
	}
	return len(p), nil
}

// String returns the output kept, saying where its start was dropped.
func (o *Output) String() string {
	o.mu.Lock()
	defer o.mu.Unlock()
	body := o.buf
	dropped := o.dropped
	if len(body) > o.limit {
		body = body[len(body)-o.limit:]
		dropped = true
	}
	text := string(body)
	if dropped {
		text = "(earlier output dropped)\n" + text
	}
	return text
}

// CallOutput returns the preview text a finished call shows.
func (r Record) CallOutput() string {
	text := strings.TrimSpace(strings.TrimPrefix(r.Preview, "(output truncated)\n"))
	if text == "" {
		return "(no output)"
	}
	return text
}

// previewText returns the end of text, where a command says how it ended.
func previewText(text string) string {
	if len(text) <= previewBytes {
		return sanitizeOutput(text)
	}
	cut := len(text) - previewBytes
	if at := strings.IndexByte(text[cut:], '\n'); at >= 0 && cut+at+1 < len(text) {
		text = text[cut+at+1:]
	} else {
		text = text[cut:]
	}
	return "(output truncated)\n" + sanitizeOutput(text)
}

// sanitizeOutput removes the terminal escape codes a command writes for color and cursor control, keeping one blank line.
func sanitizeOutput(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var b strings.Builder
	b.Grow(len(text))
	newlines := 0
	for i := 0; i < len(text); {
		switch text[i] {
		case 0x1b:
			i = skipEscape(text, i)
		case '\r', '\n':
			if newlines < 2 {
				b.WriteByte('\n')
			}
			newlines++
			i++
		case '\t':
			b.WriteByte('\t')
			newlines = 0
			i++
		default:
			if text[i] < 0x20 || text[i] == 0x7f {
				i++
				continue
			}
			b.WriteByte(text[i])
			newlines = 0
			i++
		}
	}
	return b.String()
}

// skipEscape returns the index after the escape sequence that starts at i.
func skipEscape(text string, i int) int {
	i++
	if i >= len(text) {
		return i
	}
	switch text[i] {
	case '[':
		i++
		for i < len(text) {
			c := text[i]
			i++
			if c >= 0x40 && c <= 0x7e {
				break
			}
		}
		return i
	case ']':
		i++
		for i < len(text) {
			if text[i] == 0x07 {
				return i + 1
			}
			if text[i] == 0x1b && i+1 < len(text) && text[i+1] == '\\' {
				return i + 2
			}
			i++
		}
		return i
	case '(', ')', '*', '+', '-', '.', '/', '#', '%':
		if i+1 < len(text) {
			return i + 2
		}
		return len(text)
	default:
		if text[i] >= 0x20 && text[i] <= 0x2f {
			for i < len(text) && text[i] >= 0x20 && text[i] <= 0x2f {
				i++
			}
			if i < len(text) {
				i++
			}
			return i
		}
		return i + 1
	}
}
