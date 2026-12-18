package viewmodel

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"

	"lingzhu/internal/locales"
	toolpkg "lingzhu/internal/workspace/tool"
)

// ToolMeta is what a tool row shows: its title, subject, arguments, match count, link or skill name.
type ToolMeta struct {
	Label   string
	Summary string
	Link    string
	Args    []string
	Matches int
	Skill   string
}

// ToolMetaFor builds a tool row's presentation from its call and output.
func ToolMetaFor(name, input, output string, text locales.Messages) ToolMeta {
	return ToolMetaForRoot(name, input, output, "", text)
}

// ToolMetaForRoot builds a tool row's presentation with paths shown relative to root.
func ToolMetaForRoot(name, input, output, root string, text locales.Messages) ToolMeta {
	meta := ToolMeta{Label: ToolLabel(name, text)}
	if _, tool, ok := toolpkg.MCPServerOf(name); ok {
		meta.Summary = tool
		return meta
	}
	switch name {
	case "read":
		if path := InputValue(input, "path"); path != "" {
			clean := filepath.Clean(path)
			meta.Summary = filepath.Base(clean)
			if meta.Summary == "." || meta.Summary == string(filepath.Separator) {
				meta.Summary = clean
			}
		}
		if n, ok := InputInt(input, "offset"); ok && n != 0 {
			meta.Args = append(meta.Args, fmt.Sprintf("offset=%d", n))
		}
		if n, ok := InputInt(input, "limit"); ok && n != 0 {
			meta.Args = append(meta.Args, fmt.Sprintf("limit=%d", n))
		}
	case "glob", "grep":
		path := InputValue(input, "path")
		pattern := InputValue(input, "pattern")
		meta.Summary = DirectoryLabel(path, root)
		if pattern != "" {
			meta.Args = append(meta.Args, "pattern="+oneLine(pattern))
		}
		if name == "grep" {
			if include := InputValue(input, "include"); include != "" {
				meta.Args = append(meta.Args, "include="+oneLine(include))
			}
		}
		if n, ok := ToolMatches(name, output); ok {
			meta.Matches = n
		}
	case "webfetch":
		meta.Link = InputValue(input, "url")
	case "websearch":
		meta.Summary = oneLine(InputValue(input, "query"))
	case "skill":
		meta.Skill = InputValue(input, "id")
	case "shell":
		meta.Summary = oneLineSpaces(strings.ReplaceAll(strings.ReplaceAll(InputValue(input, "command"), "\r\n", "\n"), "\r", "\n"))
	default:
		meta.Summary = ToolSummary(name, input)
	}
	return meta
}

// InputInt reads an integer argument of a tool call.
func InputInt(input, key string) (int, bool) {
	var values map[string]any
	if err := json.Unmarshal([]byte(input), &values); err != nil {
		return 0, false
	}
	value, ok := values[key]
	if !ok {
		return 0, false
	}
	switch n := value.(type) {
	case float64:
		return int(n), true
	case json.Number:
		if parsed, err := n.Int64(); err == nil {
			return int(parsed), true
		}
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(n)); err == nil {
			return parsed, true
		}
	}
	return 0, false
}

// IsImagePath reports whether a path names a still picture the read tool returns as an image.
func IsImagePath(path string) bool {
	lower := strings.ToLower(path)
	for _, ext := range []string{".png", ".jpg", ".jpeg", ".gif", ".webp"} {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// DirectoryLabel shows a search directory relative to root, with the root shown as "/".
func DirectoryLabel(path, root string) string {
	path = strings.TrimSpace(path)
	if path == "" {
		path = root
	}
	if path == "" {
		return "/"
	}
	if root != "" {
		if !filepath.IsAbs(path) && !strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "\\") {
			path = filepath.Join(root, path)
		}
		if rel, err := filepath.Rel(root, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			path = rel
		}
	}
	path = filepath.ToSlash(filepath.Clean(path))
	path = strings.TrimPrefix(path, "./")
	if path == "" || path == "." || path == "/" {
		return "/"
	}
	return path
}

// RelativePathLabel names a file relative to root when it lies under it.
func RelativePathLabel(path, root string) string {
	if path == "" {
		return ""
	}
	if root != "" {
		if !filepath.IsAbs(path) && !strings.HasPrefix(path, "/") && !strings.HasPrefix(path, "\\") {
			path = filepath.Join(root, path)
		}
		if rel, err := filepath.Rel(root, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			path = rel
		}
	}
	return filepath.ToSlash(path)
}

// oneLine collapses line breaks into spaces.
func oneLine(value string) string {
	value = strings.ReplaceAll(value, "\r\n", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	return strings.ReplaceAll(value, "\r", " ")
}

// oneLineSpaces collapses all whitespace runs into single spaces.
func oneLineSpaces(value string) string {
	return strings.Join(strings.Fields(value), " ")
}

// ToolMatches reads how many files a glob or lines a grep found.
func ToolMatches(name, output string) (int, bool) {
	output = strings.TrimSpace(output)
	if output == "" {
		return 0, false
	}
	switch name {
	case "grep":
		first, _, _ := strings.Cut(output, "\n")
		fields := strings.Fields(first)
		if len(fields) >= 3 && fields[0] == "Found" {
			if fields[1] == "at" && len(fields) >= 4 && fields[2] == "least" {
				if n, err := strconv.Atoi(fields[3]); err == nil {
					return n, true
				}
			}
			if n, err := strconv.Atoi(fields[1]); err == nil {
				return n, true
			}
		}
		if output == "No matches found" {
			return 0, true
		}
	case "glob":
		if output == "No files found" {
			return 0, true
		}
		count := 0
		for line := range strings.SplitSeq(output, "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "(") {
				continue
			}
			count++
		}
		return count, count > 0
	}
	return 0, false
}

// WebLinks lists the unique http(s) links in a tool output.
func WebLinks(output string) []string {
	seen := map[string]bool{}
	var links []string
	for i := 0; i < len(output); i++ {
		rest := output[i:]
		var scheme int
		switch {
		case strings.HasPrefix(rest, "https://"):
			scheme = 8
		case strings.HasPrefix(rest, "http://"):
			scheme = 7
		default:
			continue
		}
		end := 0
		for end < len(rest) {
			r, size := decodeRune(rest[end:])
			if urlStop(r) {
				break
			}
			end += size
		}
		url := trimURL(rest[:end], scheme)
		if len(url) > scheme && !seen[url] {
			seen[url] = true
			links = append(links, url)
		}
		i += max(end-1, scheme-1)
	}
	return links
}

// decodeRune returns the first rune of s and its byte length.
func decodeRune(s string) (rune, int) {
	for _, r := range s {
		return r, len(string(r))
	}
	return 0, 1
}

// urlStop reports whether r ends a bare URL.
func urlStop(r rune) bool {
	return unicode.IsSpace(r) || unicode.IsControl(r) || strings.ContainsRune("<>\"'`)]}（）【】《》，。、；：！？", r)
}

// trimURL drops trailing sentence punctuation and unbalanced closing brackets from a URL.
func trimURL(url string, scheme int) string {
	for len(url) > scheme {
		last := url[len(url)-1]
		drop := false
		switch last {
		case ',', '.', ';', ':', '!', '?':
			drop = true
		case ')':
			drop = strings.Count(url[scheme:], ")") > strings.Count(url[scheme:], "(")
		case ']':
			drop = strings.Count(url[scheme:], "]") > strings.Count(url[scheme:], "[")
		}
		if !drop {
			break
		}
		url = url[:len(url)-1]
	}
	return url
}

// CleanTerminalText strips ANSI escapes and normalizes line endings and trailing newlines.
func CleanTerminalText(text string) string {
	if strings.ContainsAny(text, "\x1b\x9b") {
		var b strings.Builder
		for i := 0; i < len(text); {
			if text[i] == 0x9b {
				i = skipCSI(text, i+1)
				continue
			}
			if text[i] != 0x1b {
				b.WriteByte(text[i])
				i++
				continue
			}
			i++
			if i >= len(text) {
				break
			}
			switch text[i] {
			case ']':
				i++
				for i < len(text) {
					if text[i] == 0x07 {
						i++
						break
					}
					if text[i] == 0x9c {
						i++
						break
					}
					if text[i] == 0x1b && i+1 < len(text) && text[i+1] == '\\' {
						i += 2
						break
					}
					i++
				}
			case '[':
				i = skipCSI(text, i+1)
			default:
				if text[i] >= 0x40 && text[i] <= 0x7e {
					i++
				}
			}
		}
		text = b.String()
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return strings.TrimRight(text, "\n")
}

// skipCSI advances past a CSI escape sequence's final byte.
func skipCSI(text string, i int) int {
	for i < len(text) {
		c := text[i]
		i++
		if c >= 0x40 && c <= 0x7e {
			break
		}
	}
	return i
}

// ShellLargeOutput reports whether a shell result is too large to show inline.
func ShellLargeOutput(output string) bool {
	if len(output) > 8*1024 {
		return true
	}
	lines := 1
	for i := 0; i < len(output); i++ {
		if output[i] == '\n' {
			lines++
			if lines > 120 {
				return true
			}
		}
	}
	return false
}

// ByteSize formats a byte count in the short units a tool card shows.
func ByteSize(n int) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	default:
		return fmt.Sprintf("%d B", n)
	}
}

// FileChangeKind says whether a file was created, changed or deleted.
type FileChangeKind uint8

const (
	FileModified FileChangeKind = iota
	FileCreated
	FileDeleted
)

// FileChange is one file section of a tool's diff.
type FileChange struct {
	Path      string
	Kind      FileChangeKind
	Additions int
	Deletions int
	Diff      string
}

// ParseFileChanges splits a tool's diff into its files and kinds.
func ParseFileChanges(name, input, diff, output string) []FileChange {
	diff = strings.ReplaceAll(diff, "\r\n", "\n")
	diff = strings.TrimRight(diff, "\n")
	if strings.TrimSpace(diff) == "" {
		return nil
	}
	sections := splitDiffSections(diff)
	fallbackPath := InputValue(input, "path")
	changes := make([]FileChange, 0, len(sections))
	for _, section := range sections {
		change, ok := parseFileChange(fallbackPath, output, section)
		if ok {
			changes = append(changes, change)
		}
	}
	return changes
}

// splitDiffSections cuts joined unified diffs at each file header.
func splitDiffSections(diff string) []string {
	lines := strings.Split(diff, "\n")
	var starts []int
	for i := 0; i+1 < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "--- ") || !strings.HasPrefix(lines[i+1], "+++ ") {
			continue
		}
		if i == 0 || strings.HasPrefix(lines[i], "--- a/") || strings.HasPrefix(lines[i], "--- /dev/null") {
			if len(starts) == 0 || starts[len(starts)-1] != i {
				starts = append(starts, i)
			}
		}
	}
	if len(starts) == 0 {
		return []string{diff}
	}
	sections := make([]string, 0, len(starts))
	for i, start := range starts {
		end := len(lines)
		if i+1 < len(starts) {
			end = starts[i+1]
		}
		sections = append(sections, strings.Join(lines[start:end], "\n"))
	}
	return sections
}

// parseFileChange reads one file's path, kind and line counts from a diff section.
func parseFileChange(fallbackPath, output, section string) (FileChange, bool) {
	lines := strings.Split(section, "\n")
	if len(lines) < 2 || !strings.HasPrefix(lines[0], "--- ") || !strings.HasPrefix(lines[1], "+++ ") {
		return FileChange{}, false
	}
	oldPath := diffPath(strings.TrimPrefix(lines[0], "--- "))
	newPath := diffPath(strings.TrimPrefix(lines[1], "+++ "))
	path := newPath
	if path == "" {
		path = oldPath
	}
	if path == "" {
		path = fallbackPath
	}
	if path == "" {
		return FileChange{}, false
	}
	change := FileChange{Path: path, Diff: section}
	for _, line := range lines[2:] {
		switch {
		case strings.HasPrefix(line, "+"):
			change.Additions++
		case strings.HasPrefix(line, "-"):
			change.Deletions++
		}
	}
	switch {
	case oldPath == "" || strings.Contains(output, "Created file successfully") || patchedInOutput('A', path, output):
		change.Kind = FileCreated
	case newPath == "" || patchedInOutput('D', path, output):
		change.Kind = FileDeleted
	default:
		change.Kind = FileModified
	}
	return change, true
}

// diffPath reads a file path from a diff header, empty for /dev/null.
func diffPath(header string) string {
	header = strings.TrimSpace(header)
	if header == "/dev/null" {
		return ""
	}
	if after, ok := strings.CutPrefix(header, "a/"); ok {
		return after
	}
	if after, ok := strings.CutPrefix(header, "b/"); ok {
		return after
	}
	return header
}

// patchedInOutput reports whether a patch tool output marked path added or deleted.
func patchedInOutput(status byte, path, output string) bool {
	target := string(status) + " " + path
	for line := range strings.SplitSeq(output, "\n") {
		if line == target {
			return true
		}
	}
	return false
}

// TextPart is a run of a line with whether it changed in a paired line.
type TextPart struct {
	Text    string
	Changed bool
}

// WordDiff returns the old and new lines split into changed and unchanged runs.
func WordDiff(oldText, newText string) (oldParts, newParts []TextPart) {
	oldTokens := wordTokens(oldText)
	newTokens := wordTokens(newText)
	const maxTokens = 400
	if oldText == newText {
		return []TextPart{{Text: oldText}}, []TextPart{{Text: newText}}
	}
	if len(oldTokens) == 0 || len(newTokens) == 0 || len(oldTokens) > maxTokens || len(newTokens) > maxTokens {
		return []TextPart{{Text: oldText, Changed: oldText != ""}}, []TextPart{{Text: newText, Changed: newText != ""}}
	}
	n, m := len(oldTokens), len(newTokens)
	dp := make([][]int, n+1)
	for i := range dp {
		dp[i] = make([]int, m+1)
	}
	for i := n - 1; i >= 0; i-- {
		for j := m - 1; j >= 0; j-- {
			if oldTokens[i] == newTokens[j] {
				dp[i][j] = dp[i+1][j+1] + 1
			} else {
				dp[i][j] = max(dp[i+1][j], dp[i][j+1])
			}
		}
	}
	appendPart := func(parts *[]TextPart, text string, changed bool) {
		if text == "" {
			return
		}
		if len(*parts) > 0 && (*parts)[len(*parts)-1].Changed == changed {
			(*parts)[len(*parts)-1].Text += text
			return
		}
		*parts = append(*parts, TextPart{Text: text, Changed: changed})
	}
	i, j := 0, 0
	for i < n && j < m {
		switch {
		case oldTokens[i] == newTokens[j]:
			appendPart(&oldParts, oldTokens[i], false)
			appendPart(&newParts, newTokens[j], false)
			i++
			j++
		case dp[i+1][j] >= dp[i][j+1]:
			appendPart(&oldParts, oldTokens[i], true)
			i++
		default:
			appendPart(&newParts, newTokens[j], true)
			j++
		}
	}
	for ; i < n; i++ {
		appendPart(&oldParts, oldTokens[i], true)
	}
	for ; j < m; j++ {
		appendPart(&newParts, newTokens[j], true)
	}
	return oldParts, newParts
}

// wordTokens splits a line into runs of spaces, word characters, or single symbols.
func wordTokens(s string) []string {
	var tokens []string
	runes := []rune(s)
	for i := 0; i < len(runes); {
		r := runes[i]
		kind := 0
		switch {
		case unicode.IsSpace(r):
			kind = 1
		case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
			kind = 2
		}
		j := i + 1
		for j < len(runes) && kind != 0 {
			r2 := runes[j]
			next := 0
			switch {
			case unicode.IsSpace(r2):
				next = 1
			case unicode.IsLetter(r2) || unicode.IsDigit(r2) || r2 == '_':
				next = 2
			}
			if next != kind {
				break
			}
			j++
		}
		tokens = append(tokens, string(runes[i:j]))
		i = j
	}
	return tokens
}
