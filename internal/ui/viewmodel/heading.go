package viewmodel

import (
	"strings"
	"unicode"
)

// reasoningHeading returns the latest completed heading in a reasoning body, as OpenCode picks it.
func reasoningHeading(src string) string {
	bestIndex := -1
	best := ""
	consider := func(index int, candidate string) {
		if candidate != "" && index >= bestIndex {
			bestIndex, best = index, candidate
		}
	}
	if strings.Contains(src, "<") {
		if index, value, ok := lastHTMLHeading(src); ok {
			consider(index, value)
		}
	}
	var setext string
	var prev string
	hasPrev := false
	for pos := 0; pos <= len(src); {
		lineStart := pos
		lineEnd := pos
		for lineEnd < len(src) && src[lineEnd] != '\n' && src[lineEnd] != '\r' {
			lineEnd++
		}
		line := src[lineStart:lineEnd]
		if atx, ok := parseATXHeading(line); ok {
			consider(lineStart, cleanHeading(atx))
		}
		if strong, ok := parseStrongHeading(line); ok {
			consider(lineStart, cleanHeading(strong))
		}
		if hasPrev && prev != "" && isSetextUnderline(line) {
			if cleaned := cleanHeading(prev); cleaned != "" {
				setext = cleaned
			}
		}
		prev, hasPrev = line, true
		if lineEnd >= len(src) {
			break
		}
		if src[lineEnd] == '\r' && lineEnd+1 < len(src) && src[lineEnd+1] == '\n' {
			pos = lineEnd + 2
		} else {
			pos = lineEnd + 1
		}
	}
	if bestIndex >= 0 {
		return best
	}
	return setext
}

func parseATXHeading(line string) (string, bool) {
	offset := 0
	indent := 0
	for _, ch := range line {
		if indent < 3 && (ch == ' ' || ch == '\t') {
			indent++
			offset += len(string(ch))
			continue
		}
		break
	}
	rest := line[offset:]
	hashes := 0
	for hashes < len(rest) && rest[hashes] == '#' {
		hashes++
	}
	if hashes < 1 || hashes > 6 || hashes >= len(rest) || (rest[hashes] != ' ' && rest[hashes] != '\t') {
		return "", false
	}
	trimmed := strings.TrimRight(strings.TrimLeft(rest[hashes:], " \t"), " \t")
	if trimmed == "" {
		return "", false
	}
	without := strings.TrimRight(trimmed, "#")
	if len(without) < len(trimmed) && (strings.HasSuffix(without, " ") || strings.HasSuffix(without, "\t")) {
		trimmed = strings.TrimRight(without, " \t")
	}
	return trimmed, trimmed != ""
}

func parseStrongHeading(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	for _, marker := range []string{"**", "__"} {
		if strings.HasPrefix(trimmed, marker) && strings.HasSuffix(trimmed, marker) && len(trimmed) > 2*len(marker) {
			inner := trimmed[len(marker) : len(trimmed)-len(marker)]
			if inner != "" && !strings.Contains(inner, marker) {
				return inner, true
			}
		}
	}
	return "", false
}

func isSetextUnderline(line string) bool {
	trimmed := strings.TrimRightFunc(line, unicode.IsSpace)
	if trimmed == "" {
		return false
	}
	all := func(b byte) bool {
		for i := range len(trimmed) {
			if trimmed[i] != b {
				return false
			}
		}
		return true
	}
	return all('=') || all('-')
}

func lastHTMLHeading(src string) (int, string, bool) {
	bestIndex := -1
	best := ""
	lower := strings.ToLower(src)
	for i := 0; i+3 < len(src); {
		if src[i] == '<' && (src[i+1] == 'h' || src[i+1] == 'H') && src[i+2] >= '1' && src[i+2] <= '6' &&
			(i+3 >= len(src) || !isASCIIAlnum(src[i+3])) {
			openEnd := strings.IndexByte(src[i+3:], '>')
			if openEnd < 0 {
				break
			}
			innerStart := i + 3 + openEnd + 1
			closeAt := -1
			for j := innerStart; j+4 < len(src); j++ {
				if strings.HasPrefix(lower[j:], "</h") && lower[j+3] >= '1' && lower[j+3] <= '6' && src[j+4] == '>' {
					closeAt = j
					break
				}
			}
			if closeAt >= 0 {
				cleaned := cleanHeading(stripHTMLTags(src[innerStart:closeAt]))
				if cleaned != "" {
					bestIndex, best = i, cleaned
				}
				i = closeAt + 5
				continue
			}
		}
		i++
	}
	return bestIndex, best, bestIndex >= 0
}

func isASCIIAlnum(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
}

func stripHTMLTags(src string) string {
	var out strings.Builder
	inTag := false
	for _, ch := range src {
		switch {
		case ch == '<':
			inTag = true
			out.WriteByte(' ')
		case ch == '>' && inTag:
			inTag = false
		case !inTag:
			out.WriteRune(ch)
		}
	}
	return out.String()
}

func cleanHeading(raw string) string {
	noCode := stripInlineCode(raw)
	noLinks := stripMarkdownLinks(noCode)
	var out strings.Builder
	space := false
	for _, ch := range noLinks {
		if ch == '*' || ch == '_' || ch == '~' {
			continue
		}
		if unicode.IsSpace(ch) {
			if out.Len() > 0 {
				space = true
			}
			continue
		}
		if space {
			out.WriteByte(' ')
			space = false
		}
		out.WriteRune(ch)
	}
	return out.String()
}

func stripInlineCode(src string) string {
	var out strings.Builder
	rest := src
	for {
		start := strings.IndexByte(rest, '`')
		if start < 0 {
			out.WriteString(rest)
			return out.String()
		}
		out.WriteString(rest[:start])
		after := rest[start+1:]
		end := strings.IndexByte(after, '`')
		if end > 0 {
			out.WriteString(after[:end])
			rest = after[end+1:]
		} else {
			out.WriteByte('`')
			rest = after
		}
	}
}

func stripMarkdownLinks(src string) string {
	var out strings.Builder
	rest := src
	for {
		open := strings.IndexByte(rest, '[')
		if open < 0 {
			out.WriteString(rest)
			return out.String()
		}
		out.WriteString(rest[:open])
		after := rest[open+1:]
		closeAt := strings.IndexByte(after, ']')
		if closeAt > 0 && closeAt+1 < len(after) && after[closeAt+1] == '(' {
			paren := strings.IndexByte(after[closeAt+2:], ')')
			if paren >= 0 {
				out.WriteString(after[:closeAt])
				rest = after[closeAt+2+paren+1:]
				continue
			}
		}
		out.WriteByte('[')
		rest = after
	}
}
