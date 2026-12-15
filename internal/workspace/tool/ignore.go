package tool

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

var defaultIgnoredDirs = map[string]bool{
	".git":         true,
	"node_modules": true,
	"vendor":       true,
	"dist":         true,
	"build":        true,
	"target":       true,
	"out":          true,
	".venv":        true,
	"venv":         true,
	"__pycache__":  true,
	".next":        true,
	".nuxt":        true,
	".cache":       true,
	"coverage":     true,
	".build":       true,
	".gradle":      true,
	".idea":        true,
}

// ignoreRule is one parsed .gitignore or .ignore pattern rooted at a relative directory.
type ignoreRule struct {
	base     string
	pattern  string
	re       *regexp.Regexp
	negated  bool
	dirOnly  bool
	anchored bool
}

// matches reports whether the rule matches a path relative to the walk root.
func (r ignoreRule) matches(rel string, isDir bool) bool {
	if r.dirOnly && !isDir {
		return false
	}
	local := rel
	if r.base != "" {
		prefix := r.base + "/"
		if !strings.HasPrefix(rel, prefix) {
			return false
		}
		local = rel[len(prefix):]
	}
	if local == "" {
		return false
	}
	if r.anchored {
		return r.re.MatchString(local)
	}
	name := local
	if at := strings.LastIndexByte(name, '/'); at >= 0 {
		name = name[at+1:]
	}
	return r.re.MatchString(name)
}

// treeWalker walks a directory tree while applying ignore and hidden-file rules.
type treeWalker struct {
	ctx           context.Context
	includeHidden bool
	visit         func(path, rel string, entry fs.DirEntry) error
	rules         []ignoreRule
}

// walkTree walks root depth-first, calling visit for each visible file; fs.SkipAll from visit stops cleanly.
func walkTree(ctx context.Context, root string, includeHidden bool, visit func(path, rel string, entry fs.DirEntry) error) error {
	walker := &treeWalker{ctx: ctx, includeHidden: includeHidden, visit: visit}
	err := walker.walkDir(root, "", true)
	if errors.Is(err, fs.SkipAll) {
		return nil
	}
	return err
}

// walkDir walks one directory, pushing its ignore files for its children.
func (w *treeWalker) walkDir(absDir, relDir string, root bool) error {
	if err := w.ctx.Err(); err != nil {
		return err
	}
	start := len(w.rules)
	defer func() { w.rules = w.rules[:start] }()
	w.loadRules(absDir, relDir)
	entries, err := os.ReadDir(absDir)
	if err != nil {
		if root {
			return err
		}
		return nil
	}
	for _, entry := range entries {
		if err := w.ctx.Err(); err != nil {
			return err
		}
		name := entry.Name()
		if name == ".git" {
			continue
		}
		rel := name
		if relDir != "" {
			rel = relDir + "/" + name
		}
		if entry.IsDir() {
			if defaultIgnoredDirs[name] || !w.includeHidden && strings.HasPrefix(name, ".") || w.ignored(rel, true) {
				continue
			}
			if err := w.walkDir(filepath.Join(absDir, name), rel, false); err != nil {
				return err
			}
			continue
		}
		if !w.includeHidden && strings.HasPrefix(name, ".") {
			continue
		}
		if w.ignored(rel, false) {
			continue
		}
		if err := w.visit(filepath.Join(absDir, name), rel, entry); err != nil {
			return err
		}
	}
	return nil
}

// loadRules appends the ignore rules declared in one directory.
func (w *treeWalker) loadRules(absDir, relDir string) {
	for _, name := range []string{".gitignore", ".ignore"} {
		data, err := os.ReadFile(filepath.Join(absDir, name))
		if err != nil {
			continue
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			if rule, ok := parseIgnoreRule(line, relDir); ok {
				w.rules = append(w.rules, rule)
			}
		}
	}
}

// ignored reports whether any rule ignores rel, with the last matching rule winning.
func (w *treeWalker) ignored(rel string, isDir bool) bool {
	ignored := false
	for _, rule := range w.rules {
		if rule.matches(rel, isDir) {
			ignored = !rule.negated
		}
	}
	return ignored
}

// parseIgnoreRule compiles one gitignore line relative to base.
func parseIgnoreRule(raw, base string) (ignoreRule, bool) {
	line := strings.TrimRight(raw, " \t\r")
	if line == "" || strings.HasPrefix(line, "#") {
		return ignoreRule{}, false
	}
	if strings.HasPrefix(line, `\#`) || strings.HasPrefix(line, `\!`) {
		line = line[1:]
	}
	negated := strings.HasPrefix(line, "!")
	if negated {
		line = strings.TrimPrefix(line, "!")
	}
	if line == "" {
		return ignoreRule{}, false
	}
	dirOnly := strings.HasSuffix(line, "/")
	line = strings.TrimSuffix(line, "/")
	if line == "" {
		return ignoreRule{}, false
	}
	anchored := strings.HasPrefix(line, "/") || strings.Contains(line, "/")
	line = strings.TrimPrefix(line, "/")
	line = strings.ReplaceAll(line, `\`, "/")
	re, err := globRegexp(line)
	if err != nil {
		return ignoreRule{}, false
	}
	return ignoreRule{base: base, pattern: line, re: re, negated: negated, dirOnly: dirOnly, anchored: anchored}, true
}
