package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

const (
	searchLimit    = 100
	searchMaxLimit = 1000
)

// Glob finds files by path pattern.
type Glob struct{}

type globInput struct {
	Pattern string `json:"pattern"`
	Path    string `json:"path"`
	Hidden  bool   `json:"hidden"`
	Limit   int    `json:"limit"`
}

func (Glob) Name() string { return "glob" }

func (Glob) Definition() agent.ToolDef {
	return definition("glob",
		`Search file paths using a glob pattern (examples: "**/*.ts", "src/**/*.tsx").`,
		`{"type":"object","properties":{"pattern":{"type":"string","description":"Glob pattern to match files against"},"path":{"type":"string","description":"Directory to search. Defaults to the current working directory."},"hidden":{"type":"boolean","description":"Include hidden files and directories (default: false)"},"limit":{"type":"integer","description":"Maximum number of matching files to return (default: 100)"}},"required":["pattern"]}`)
}

// Requests reports none: finding files is a read, allowed anywhere.
func (t Glob) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in globInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Pattern) == "" {
		return nil, fmt.Errorf("pattern must not be empty")
	}
	if _, err := env.resolve(in.Path); err != nil {
		return nil, err
	}
	return []permission.Request{{
		Action:    "glob",
		Resources: []string{in.Pattern},
		Save:      []string{in.Pattern},
	}}, nil
}

func (t Glob) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in globInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	pattern := strings.ReplaceAll(strings.TrimSpace(in.Pattern), `\`, "/")
	if pattern == "" {
		return agent.ToolResult{}, fmt.Errorf("pattern must not be empty")
	}
	info, err := env.resolve(in.Path)
	if err != nil {
		return agent.ToolResult{}, err
	}
	rootInfo, err := filepath.Abs(info.abs)
	if err != nil {
		return agent.ToolResult{}, err
	}
	stat, err := os.Stat(rootInfo)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if !stat.IsDir() {
		return agent.ToolResult{}, fmt.Errorf("search path is not a directory: %s", in.Path)
	}
	re, err := globRegexp(pattern)
	if err != nil {
		return agent.ToolResult{}, fmt.Errorf("invalid glob: %w", err)
	}
	limit := in.Limit
	if limit <= 0 {
		limit = searchLimit
	}
	if limit > searchMaxLimit {
		limit = searchMaxLimit
	}
	var matches []string
	truncated := false
	progress := newProgressThrottle(ctx)
	err = filepath.WalkDir(rootInfo, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if entry != nil && entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if path == rootInfo {
			return nil
		}
		rel, relErr := filepath.Rel(rootInfo, path)
		if relErr != nil {
			return nil
		}
		name := filepath.ToSlash(rel)
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return fs.SkipDir
			}
			if !in.Hidden && strings.HasPrefix(entry.Name(), ".") {
				return fs.SkipDir
			}
			return nil
		}
		if !in.Hidden && hasHidden(name) {
			return nil
		}
		if globMatch(re, pattern, name) {
			display := name
			if within(env.Workspace, path) {
				if rel, relErr := filepath.Rel(env.Workspace, path); relErr == nil {
					display = filepath.ToSlash(rel)
				}
			} else {
				display = filepath.ToSlash(path)
			}
			matches = append(matches, display)
			progress.report(func() string {
				return strings.Join(matches, "\n")
			})
			if len(matches) >= limit {
				truncated = true
				return fs.SkipAll
			}
		}
		return nil
	})
	if err != nil {
		return agent.ToolResult{}, err
	}
	if len(matches) == 0 {
		return agent.ToolResult{Output: "No files found"}, nil
	}
	out := strings.Join(matches, "\n")
	if truncated {
		out += fmt.Sprintf("\n\n(Results are truncated: showing first %d results. Consider using a more specific path or pattern.)", len(matches))
	}
	return agent.ToolResult{Output: out}, nil
}
