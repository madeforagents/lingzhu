package tool

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

const (
	grepMaxFile  = 2 * 1024 * 1024
	grepMaxLine  = 400
	grepMaxBytes = 50 * 1024
)

// Grep searches file contents for a pattern.
type Grep struct{}

type grepInput struct {
	Pattern       string `json:"pattern"`
	Path          string `json:"path"`
	Include       string `json:"include"`
	Literal       bool   `json:"literal"`
	CaseSensitive *bool  `json:"caseSensitive"`
	Limit         int    `json:"limit"`
}

func (Grep) Name() string { return "grep" }

func (Grep) Definition() agent.ToolDef {
	return definition("grep",
		"Search file contents using regular expression syntax or literal text matching. Use it to locate specific code, symbols, or text patterns, and narrow searches with `path` or `include`. Returns matching file paths, line numbers, and line previews.",
		`{"type":"object","properties":{"pattern":{"type":"string","description":"Regular expression or literal text to match in file contents"},"path":{"type":"string","description":"File or directory to search. Defaults to the current working directory."},"include":{"type":"string","description":"Glob pattern to filter files (for example, \"*.js\" or \"*.{ts,tsx}\")"},"literal":{"type":"boolean","description":"Treat pattern as exact text instead of a regular expression (default: false)"},"caseSensitive":{"type":"boolean","description":"Use case-sensitive matching (default: true)"},"limit":{"type":"integer","description":"Maximum number of matching lines to return (default: 100)"}},"required":["pattern"]}`)
}

// Requests reports none: searching contents is a read, allowed anywhere.
func (t Grep) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in grepInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	if in.Pattern == "" {
		return nil, fmt.Errorf("pattern must not be empty")
	}
	if _, err := env.resolve(in.Path); err != nil {
		return nil, err
	}
	return []permission.Request{{
		Action:    "grep",
		Resources: []string{in.Pattern},
		Save:      []string{in.Pattern},
	}}, nil
}

// grepMatch is one matching line.
type grepMatch struct {
	path string
	line int
	text string
}

func (t Grep) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in grepInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	if in.Pattern == "" {
		return agent.ToolResult{}, fmt.Errorf("pattern must not be empty")
	}
	info, err := env.resolve(in.Path)
	if err != nil {
		return agent.ToolResult{}, err
	}
	caseSensitive := in.CaseSensitive == nil || *in.CaseSensitive
	var (
		re       *regexp.Regexp
		literal  string
		contains func(string) bool
	)
	if in.Literal {
		literal = in.Pattern
		if !caseSensitive {
			literal = strings.ToLower(literal)
		}
		contains = func(line string) bool {
			if caseSensitive {
				return strings.Contains(line, literal)
			}
			return strings.Contains(strings.ToLower(line), literal)
		}
	} else {
		expr := in.Pattern
		if !caseSensitive {
			expr = "(?i)" + expr
		}
		re, err = regexp.Compile(expr)
		if err != nil {
			return agent.ToolResult{}, fmt.Errorf("invalid regex pattern: %w", err)
		}
		contains = func(line string) bool { return re.MatchString(line) }
	}
	var include *regexp.Regexp
	if strings.TrimSpace(in.Include) != "" {
		include, err = globRegexp(strings.TrimSpace(in.Include))
		if err != nil {
			return agent.ToolResult{}, fmt.Errorf("invalid include glob: %w", err)
		}
	}
	limit := in.Limit
	if limit <= 0 {
		limit = searchLimit
	}
	if limit > searchMaxLimit {
		limit = searchMaxLimit
	}
	stat, err := os.Stat(info.abs)
	if err != nil {
		return agent.ToolResult{}, err
	}
	isDir := stat.IsDir()
	var matches []grepMatch
	truncated := false
	progress := newProgressThrottle(ctx)
	addFile := func(path string) error {
		if len(matches) >= limit {
			truncated = true
			return fs.SkipAll
		}
		if include != nil && isDir {
			rel, relErr := filepath.Rel(info.abs, path)
			if relErr != nil {
				rel = path
			}
			name := filepath.ToSlash(rel)
			if !globMatch(include, filepath.ToSlash(in.Include), name) {
				return nil
			}
		}
		found, err := grepFile(path, contains, limit-len(matches), env.Workspace)
		if err != nil {
			return nil
		}
		if len(found) > 0 {
			matches = append(matches, found...)
			progress.report(func() string {
				var b strings.Builder
				grepMatches(&b, matches)
				return b.String()
			})
		}
		if len(found) > 0 && len(matches) >= limit {
			truncated = true
			return fs.SkipAll
		}
		return nil
	}
	if isDir {
		err = filepath.WalkDir(info.abs, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if entry.IsDir() {
				name := entry.Name()
				if path != info.abs && (name == ".git" || name == "node_modules" || name == "vendor" || name == "dist" || name == "build" || name == "target" || strings.HasPrefix(name, ".")) {
					return fs.SkipDir
				}
				return nil
			}
			if strings.HasPrefix(entry.Name(), ".") {
				return nil
			}
			return addFile(path)
		})
		if err != nil {
			return agent.ToolResult{}, err
		}
	} else {
		if err := addFile(info.abs); err != nil {
			return agent.ToolResult{}, err
		}
	}
	if len(matches) == 0 {
		return agent.ToolResult{Output: "No matches found"}, nil
	}
	var b strings.Builder
	if truncated {
		fmt.Fprintf(&b, "Found at least %d matches\n", len(matches))
	} else {
		fmt.Fprintf(&b, "Found %d matches\n", len(matches))
	}
	grepMatches(&b, matches)
	if truncated {
		b.WriteString(fmt.Sprintf("\n(Results are truncated: showing first %d results. Consider using a more specific path or pattern.)\n", len(matches)))
	}
	return agent.ToolResult{Output: b.String()}, nil
}

// grepMatches lists matches grouped by file, stopping at the byte cap.
func grepMatches(b *strings.Builder, matches []grepMatch) {
	current := ""
	for _, match := range matches {
		if match.path != current {
			if current != "" {
				b.WriteString("\n")
			}
			current = match.path
			b.WriteString(current)
			b.WriteString(":\n")
		}
		fmt.Fprintf(b, "  Line %d: %s\n", match.line, match.text)
		if b.Len() >= grepMaxBytes {
			b.WriteString("\n(output truncated)\n")
			return
		}
	}
}

// grepFile returns the matching lines of one file.
func grepFile(path string, contains func(string) bool, limit int, workspace string) ([]grepMatch, error) {
	info, err := os.Stat(path)
	if err != nil || info.Size() > grepMaxFile {
		return nil, err
	}
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	display := filepath.ToSlash(path)
	if rel, relErr := filepath.Rel(workspace, path); relErr == nil && within(workspace, path) {
		display = filepath.ToSlash(rel)
	}
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var out []grepMatch
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := scanner.Text()
		if strings.IndexByte(line, 0) >= 0 {
			return nil, nil
		}
		if !contains(line) {
			continue
		}
		text := strings.TrimRight(line, " \t\r")
		if len(text) > grepMaxLine {
			text = text[:grepMaxLine] + "…"
		}
		out = append(out, grepMatch{path: display, line: lineNo, text: text})
		if len(out) >= limit {
			break
		}
	}
	return out, scanner.Err()
}
