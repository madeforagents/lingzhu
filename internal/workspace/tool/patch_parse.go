package tool

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
)

// patchHunk is one file operation in a patch.
type patchHunk struct {
	kind     string
	path     string
	movePath string
	contents string
	chunks   []patchChunk
}

// patchChunk is one @@ section of an update: lines to find and lines to write.
type patchChunk struct {
	oldLines      []string
	newLines      []string
	changeContext string
	named         bool
	endOfFile     bool
}

// patchReplacement swaps lines out of a file at one start position.
type patchReplacement struct {
	start  int
	remove int
	insert []string
}

// parsePatchText reads a Begin Patch text into its file operations.
func parsePatchText(patchText string) ([]patchHunk, error) {
	lines := strings.Split(strings.TrimSuffix(strings.TrimSpace(stripPatchHeredoc(patchText)), "\r"), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimSuffix(line, "\r")
	}
	begin := -1
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == patchBegin {
		begin = 0
	}
	end := -1
	if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == patchEnd {
		end = len(lines) - 1
	}
	if begin == -1 {
		return nil, fmt.Errorf("the first line of the patch must be '%s'", patchBegin)
	}
	if end == -1 || begin >= end {
		return nil, fmt.Errorf("the last line of the patch must be '%s'", patchEnd)
	}
	var hunks []patchHunk
	index := begin + 1
	for index < end {
		header := strings.TrimSpace(lines[index])
		if index == begin+1 && strings.HasPrefix(header, "*** Environment ID: ") &&
			strings.TrimSpace(strings.TrimPrefix(header, "*** Environment ID: ")) != "" {
			index++
			continue
		}
		switch {
		case strings.HasPrefix(header, patchAdd):
			path := strings.TrimSpace(strings.TrimPrefix(header, patchAdd))
			content, next, err := parsePatchAdd(lines, index+1, end, path)
			if err != nil {
				return nil, err
			}
			hunks = append(hunks, patchHunk{kind: "add", path: path, contents: content})
			index = next
		case strings.HasPrefix(header, patchDelete):
			path := strings.TrimSpace(strings.TrimPrefix(header, patchDelete))
			if index+1 < end {
				next := strings.TrimSpace(lines[index+1])
				if !isPatchBoundary(next) {
					if strings.HasPrefix(next, "*** ") {
						return nil, patchInvalidHunk(next, index+2, "")
					}
					return nil, patchInvalidHunk(next, index+2, fmt.Sprintf("unexpected line after Delete File '%s': Delete hunks do not contain body lines", path))
				}
			}
			hunks = append(hunks, patchHunk{kind: "delete", path: path})
			index++
		case strings.HasPrefix(header, patchUpdate):
			path := strings.TrimSpace(strings.TrimPrefix(header, patchUpdate))
			next := index + 1
			for next < end && strings.TrimRight(lines[next], " \t") == patchEOFMark {
				next++
			}
			movePath := ""
			if next < end {
				move := strings.TrimRight(lines[next], " \t")
				if move == "*** Move to:" || strings.HasPrefix(move, patchMove) {
					movePath = strings.TrimSpace(strings.TrimPrefix(move, patchMove))
					if movePath == "" {
						return nil, patchInvalidHunk(strings.TrimSpace(lines[next]), next+1, fmt.Sprintf("move destination for '%s' must not be empty", path))
					}
					next++
				}
			}
			chunks, after, err := parsePatchUpdate(lines, next, end, path, index)
			if err != nil {
				return nil, err
			}
			hunks = append(hunks, patchHunk{kind: "update", path: path, movePath: movePath, chunks: chunks})
			index = after
		default:
			return nil, patchInvalidHunk(header, index+1, "")
		}
	}
	return hunks, nil
}

// patchInvalidHunk phrases a parse error at one line of the patch.
func patchInvalidHunk(line string, lineNumber int, reason string) error {
	if reason != "" {
		return fmt.Errorf("invalid hunk at line %d: %s", lineNumber, reason)
	}
	return fmt.Errorf("invalid hunk at line %d: '%s' is not a valid hunk header. Valid hunk headers: '*** Add File: {path}', '*** Delete File: {path}', '*** Update File: {path}'", lineNumber, line)
}

// parsePatchAdd reads the + lines of an Add File section.
func parsePatchAdd(lines []string, start, end int, path string) (string, int, error) {
	var content strings.Builder
	index := start
	for index < end && !isPatchBoundary(strings.TrimSpace(lines[index])) {
		if !strings.HasPrefix(lines[index], "+") {
			line := strings.TrimSpace(lines[index])
			return "", 0, patchInvalidHunk(line, index+1, fmt.Sprintf("invalid Add File line for '%s': expected a line starting with '+', got '%s'", path, line))
		}
		content.WriteString(lines[index][1:])
		content.WriteByte('\n')
		index++
	}
	return content.String(), index, nil
}

// parsePatchUpdate reads the @@ chunks of an Update File section.
func parsePatchUpdate(lines []string, start, end int, path string, hunk int) ([]patchChunk, int, error) {
	var chunks []patchChunk
	index := start
	afterEndOfFile := false
	for index < end {
		line := lines[index]
		updateLine := strings.TrimRight(line, " \t")
		if afterEndOfFile {
			if updateLine == "" {
				index++
				continue
			}
			if updateLine == "@@" || strings.HasPrefix(updateLine, "@@ ") {
				afterEndOfFile = false
			} else if isPatchBoundary(updateLine) {
				break
			} else {
				return nil, 0, patchInvalidHunk(line, index+1, fmt.Sprintf("expected update hunk to start with a @@ context marker, got: '%s'", line))
			}
		}
		if updateLine == patchEOFMark {
			if len(chunks) > 0 {
				last := &chunks[len(chunks)-1]
				if len(last.oldLines) == 0 && len(last.newLines) == 0 {
					return nil, 0, patchInvalidHunk(updateLine, index+1, "update hunk does not contain any lines")
				}
				last.endOfFile = true
				afterEndOfFile = true
			}
			index++
			continue
		}
		if isPatchBoundary(updateLine) {
			break
		}
		if updateLine == "@@" || strings.HasPrefix(updateLine, "@@ ") {
			if len(chunks) > 0 {
				previous := chunks[len(chunks)-1]
				if len(previous.oldLines) == 0 && len(previous.newLines) == 0 {
					return nil, 0, patchInvalidHunk(line, index+1, "unexpected line found in update hunk: every line should start with ' ' (context line), '+' (added line), or '-' (removed line)")
				}
			}
			chunk := patchChunk{}
			if updateLine != "@@" {
				chunk.changeContext = updateLine[len("@@ "):]
				chunk.named = true
			}
			chunks = append(chunks, chunk)
			index++
			continue
		}
		if len(chunks) == 0 {
			chunks = append(chunks, patchChunk{})
		}
		chunk := &chunks[len(chunks)-1]
		switch {
		case line == "":
			chunk.oldLines = append(chunk.oldLines, "")
			chunk.newLines = append(chunk.newLines, "")
		case strings.HasPrefix(line, " "):
			chunk.oldLines = append(chunk.oldLines, line[1:])
			chunk.newLines = append(chunk.newLines, line[1:])
		case strings.HasPrefix(line, "-"):
			chunk.oldLines = append(chunk.oldLines, line[1:])
		case strings.HasPrefix(line, "+"):
			chunk.newLines = append(chunk.newLines, line[1:])
		default:
			populated := len(chunk.oldLines) > 0 || len(chunk.newLines) > 0
			if populated {
				return nil, 0, patchInvalidHunk(line, index+1, fmt.Sprintf("expected update hunk to start with a @@ context marker, got: '%s'", line))
			}
			return nil, 0, patchInvalidHunk(line, index+1, "unexpected line found in update hunk: every line should start with ' ' (context line), '+' (added line), or '-' (removed line)")
		}
		index++
	}
	if len(chunks) == 0 {
		return nil, 0, patchInvalidHunk(strings.TrimSpace(lines[hunk]), hunk+1, fmt.Sprintf("update file hunk for path '%s' is empty", path))
	}
	last := chunks[len(chunks)-1]
	if len(last.oldLines) == 0 && len(last.newLines) == 0 {
		line := ""
		if index < len(lines) {
			line = strings.TrimSpace(lines[index])
		}
		if line == patchEnd {
			return nil, 0, patchInvalidHunk(line, index+1, "update hunk does not contain any lines")
		}
		return nil, 0, patchInvalidHunk(line, index+1, "unexpected line found in update hunk: every line should start with ' ' (context line), '+' (added line), or '-' (removed line)")
	}
	return chunks, index, nil
}

// isPatchBoundary reports whether a trimmed line starts a new file operation or ends the patch.
func isPatchBoundary(line string) bool {
	return line == patchEnd || strings.HasPrefix(line, patchAdd) ||
		strings.HasPrefix(line, patchDelete) || strings.HasPrefix(line, patchUpdate)
}

// stripPatchHeredoc unwraps a heredoc wrapper a shell may have put around the patch.
func stripPatchHeredoc(input string) string {
	text := strings.TrimSpace(input)
	rest := text
	if strings.HasPrefix(rest, "cat") {
		after := strings.TrimLeft(rest[len("cat"):], " \t")
		if strings.HasPrefix(after, "<<") {
			rest = after
		}
	}
	if !strings.HasPrefix(rest, "<<") {
		return input
	}
	rest = rest[len("<<"):]
	var quote byte
	if len(rest) > 0 && (rest[0] == '\'' || rest[0] == '"') {
		quote = rest[0]
		rest = rest[1:]
	}
	end := 0
	for end < len(rest) && (rest[end] == '_' || '0' <= rest[end] && rest[end] <= '9' || 'a' <= rest[end] && rest[end] <= 'z' || 'A' <= rest[end] && rest[end] <= 'Z') {
		end++
	}
	if end == 0 {
		return input
	}
	delim := rest[:end]
	rest = rest[end:]
	if quote != 0 {
		if len(rest) == 0 || rest[0] != quote {
			return input
		}
		rest = rest[1:]
	}
	newline := strings.Index(rest, "\n")
	if newline == -1 || strings.TrimSpace(rest[:newline]) != "" {
		return input
	}
	rest = rest[newline+1:]
	marker := "\n" + delim
	at := strings.LastIndex(rest, marker)
	if at == -1 || strings.TrimSpace(rest[at+len(marker):]) != "" {
		return input
	}
	return rest[:at]
}

// derivePatchContent applies update chunks to a file's text and returns the result.
func derivePatchContent(path string, chunks []patchChunk, original string) (string, error) {
	bom := strings.HasPrefix(original, "\uFEFF")
	lines := strings.Split(strings.TrimPrefix(original, "\uFEFF"), "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	replacements, err := patchReplacements(lines, path, chunks)
	if err != nil {
		return "", err
	}
	for _, replacement := range slices.Backward(replacements) {
		next := make([]string, 0, len(lines)-replacement.remove+len(replacement.insert))
		next = append(next, lines[:replacement.start]...)
		next = append(next, replacement.insert...)
		next = append(next, lines[replacement.start+replacement.remove:]...)
		lines = next
	}
	lines = append(lines, "")
	out := strings.Join(lines, "\n")
	if bom {
		out = "\uFEFF" + out
	}
	return out, nil
}

// patchReplacements locates every chunk's old lines in the file, in file order.
func patchReplacements(lines []string, path string, chunks []patchChunk) ([]patchReplacement, error) {
	var replacements []patchReplacement
	lineIndex := 0
	for _, chunk := range chunks {
		if chunk.named {
			at := seekPatchLines(lines, []string{chunk.changeContext}, lineIndex, false)
			if at == -1 {
				return nil, fmt.Errorf("failed to find context '%s' in %s", chunk.changeContext, path)
			}
			lineIndex = at + 1
		}
		if len(chunk.oldLines) == 0 {
			replacements = append(replacements, patchReplacement{start: len(lines), insert: chunk.newLines})
			continue
		}
		oldLines, newLines := chunk.oldLines, chunk.newLines
		found := seekPatchLines(lines, oldLines, lineIndex, chunk.endOfFile)
		if found == -1 && oldLines[len(oldLines)-1] == "" {
			oldLines = oldLines[:len(oldLines)-1]
			if len(newLines) > 0 && newLines[len(newLines)-1] == "" {
				newLines = newLines[:len(newLines)-1]
			}
			found = seekPatchLines(lines, oldLines, lineIndex, chunk.endOfFile)
		}
		if found == -1 && !slices.ContainsFunc(chunk.oldLines, func(line string) bool { return line != "" }) {
			if len(chunk.oldLines) == 1 {
				return nil, fmt.Errorf("failed to find an expected blank line in %s", path)
			}
			return nil, fmt.Errorf("failed to find %d consecutive blank lines in %s", len(chunk.oldLines), path)
		}
		if found == -1 {
			return nil, fmt.Errorf("failed to find expected lines in %s:\n%s", path, strings.Join(chunk.oldLines, "\n"))
		}
		replacements = append(replacements, patchReplacement{start: found, remove: len(oldLines), insert: newLines})
		lineIndex = found + len(oldLines)
	}
	slices.SortFunc(replacements, func(a, b patchReplacement) int {
		switch {
		case a.start < b.start:
			return -1
		case a.start > b.start:
			return 1
		default:
			return 0
		}
	})
	return replacements, nil
}

// seekPatchLines finds a pattern of lines from start on, trying exact matches first.
func seekPatchLines(lines, pattern []string, start int, eof bool) int {
	if len(pattern) == 0 {
		return -1
	}
	compares := []func(string, string) bool{
		func(a, b string) bool { return a == b },
		func(a, b string) bool {
			return strings.TrimRightFunc(a, unicode.IsSpace) == strings.TrimRightFunc(b, unicode.IsSpace)
		},
		func(a, b string) bool { return strings.TrimSpace(a) == strings.TrimSpace(b) },
		func(a, b string) bool { return patchNormalizeLine(a) == patchNormalizeLine(b) },
	}
	if eof {
		offset := len(lines) - len(pattern)
		if offset < start {
			return -1
		}
		for _, compare := range compares {
			if patchLinesMatch(lines, pattern, offset, compare) {
				return offset
			}
		}
		return -1
	}
	for _, compare := range compares {
		for offset := start; offset <= len(lines)-len(pattern); offset++ {
			if patchLinesMatch(lines, pattern, offset, compare) {
				return offset
			}
		}
	}
	return -1
}

// patchLinesMatch reports whether the lines at offset match the pattern under compare.
func patchLinesMatch(lines, pattern []string, offset int, compare func(string, string) bool) bool {
	for i, line := range pattern {
		if !compare(lines[offset+i], line) {
			return false
		}
	}
	return true
}

var patchLineVariants = strings.NewReplacer(
	"‘", "'", "’", "'", "‚", "'", "‛", "'",
	"“", "\"", "”", "\"", "„", "\"", "‟", "\"",
	"‐", "-", "‑", "-", "‒", "-", "–", "-", "—", "-", "―", "-", "−", "-",
	"\u00A0", " ", "\u2002", " ", "\u2003", " ", "\u2004", " ", "\u2005", " ", "\u2006", " ", "\u2007", " ", "\u2008", " ", "\u2009", " ", "\u200A", " ", "\u202F", " ", "\u205F", " ", "\u3000", " ",
)

// patchNormalizeLine folds fancy punctuation and wide spaces so a copied line still matches.
func patchNormalizeLine(line string) string {
	return patchLineVariants.Replace(strings.TrimSpace(line))
}
