package job

import "strings"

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
