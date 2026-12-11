package app

import (
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
)

// historyState is one conversation's prompt history and where up/down navigation stands in it.
type historyState struct {
	entries []string
	index   int
	stash   string
}

// historyFor returns a conversation's prompt history state.
func (a *App) historyFor(id uint64) *historyState {
	if a.histories == nil {
		a.histories = map[uint64]*historyState{}
	}
	st := a.histories[id]
	if st == nil {
		st = &historyState{index: -1}
		a.histories[id] = st
	}
	return st
}

// recordHistory remembers a sent prompt for up/down recall.
func (a *App) recordHistory(id uint64, text string) {
	if text == "" {
		return
	}
	st := a.historyFor(id)
	if len(st.entries) == 0 || st.entries[len(st.entries)-1] != text {
		st.entries = append(st.entries, text)
		if len(st.entries) > 100 {
			st.entries = st.entries[len(st.entries)-100:]
		}
	}
	st.index = -1
}

// mentionToken finds a trailing @token at the draft's end, returning its start and query.
func mentionToken(text string) (int, string, bool) {
	at := strings.LastIndex(text, "@")
	if at < 0 {
		return 0, "", false
	}
	if at > 0 {
		prev := text[at-1]
		if prev != ' ' && prev != '\t' && prev != '\n' {
			return 0, "", false
		}
	}
	token := text[at+1:]
	if strings.ContainsAny(token, " \t\n") {
		return 0, "", false
	}
	return at, token, true
}

var errStopWalk = fs.SkipAll

// workspaceFileList lists a workspace's files for @mentions, cached per folder. Hidden and build-output trees are skipped.
func (a *App) workspaceFileList(workspace string) []string {
	if workspace == "" {
		return nil
	}
	if a.workspaceFiles != nil {
		if files, ok := a.workspaceFiles[workspace]; ok {
			return files
		}
	} else {
		a.workspaceFiles = map[string][]string{}
	}
	skip := map[string]bool{".git": true, "node_modules": true, "vendor": true, "dist": true, "build": true, "target": true, "out": true, ".build": true}
	var files []string
	_ = filepath.WalkDir(workspace, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if path == workspace {
			return nil
		}
		name := entry.Name()
		if entry.IsDir() {
			if skip[name] || strings.HasPrefix(name, ".") {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(workspace, path)
		if err != nil {
			return nil
		}
		files = append(files, filepath.ToSlash(rel))
		if len(files) >= 6000 {
			return errStopWalk
		}
		return nil
	})
	a.workspaceFiles[workspace] = files
	return files
}

// fuzzyFiles ranks files against a mention query: basename matches first, then path matches, then subsequence matches, shortest first within a rank.
func fuzzyFiles(files []string, query string, limit int) []string {
	if query == "" {
		out := append([]string(nil), files...)
		sort.Slice(out, func(i, j int) bool { return len(out[i]) < len(out[j]) })
		if len(out) > limit {
			out = out[:limit]
		}
		return out
	}
	type scored struct {
		path  string
		score int
	}
	q := strings.ToLower(query)
	var matches []scored
	for _, path := range files {
		lower := strings.ToLower(path)
		base := lower
		if _, after, found := strings.CutLast(lower, "/"); found {
			base = after
		}
		score := 0
		switch {
		case strings.Contains(base, q):
			score = 3
		case strings.Contains(lower, q):
			score = 2
		case subsequence(lower, q):
			score = 1
		}
		if score > 0 {
			matches = append(matches, scored{path, score})
		}
	}
	sort.Slice(matches, func(i, j int) bool {
		if matches[i].score != matches[j].score {
			return matches[i].score > matches[j].score
		}
		if len(matches[i].path) != len(matches[j].path) {
			return len(matches[i].path) < len(matches[j].path)
		}
		return matches[i].path < matches[j].path
	})
	out := make([]string, 0, min(limit, len(matches)))
	for _, m := range matches {
		if len(out) >= limit {
			break
		}
		out = append(out, m.path)
	}
	return out
}

// subsequence reports whether every rune of q appears in order in s.
func subsequence(s, q string) bool {
	sRunes := []rune(s)
	qRunes := []rune(q)
	j := 0
	for i := 0; i < len(sRunes) && j < len(qRunes); i++ {
		if sRunes[i] == qRunes[j] {
			j++
		}
	}
	return j == len(qRunes)
}

// setMentionIndex stores a conversation's suggestion index.
func (a *App) setMentionIndex(id uint64, index int) {
	if a.mentionIndex == nil {
		a.mentionIndex = map[uint64]int{}
	}
	a.mentionIndex[id] = index
}
