// Package instructions discovers the AGENTS.md files a workspace inherits:
// the app's global one, then CLAUDE.md or AGENTS.md from the workspace up to
// the project root, as opencode does.
package instructions

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Snapshot is the instruction text a model reads and the digest of every
// file it came from. The digests let a conversation name what changed.
type Snapshot struct {
	Text    string
	Digests map[string]string
}

// Discover reads the instruction files for workspace. globalDir is the
// app's global configuration directory; the home directory is consulted for
// ~/.claude/CLAUDE.md when the global AGENTS.md is absent.
func Discover(workspace, globalDir, homeDir string) Snapshot {
	files := discoverFiles(workspace, globalDir, homeDir)
	snapshot := Snapshot{
		Digests: make(map[string]string, len(files)),
	}
	var text strings.Builder
	for _, file := range files {
		if text.Len() > 0 {
			text.WriteString("\n\n")
		}
		text.WriteString("Instructions from: ")
		text.WriteString(filepath.ToSlash(file.path))
		text.WriteString("\n")
		text.WriteString(file.content)
		snapshot.Digests[file.path] = digest(file.content)
	}
	snapshot.Text = text.String()
	return snapshot
}

type instructionFile struct {
	path    string
	content string
}

func discoverFiles(workspace, globalDir, homeDir string) []instructionFile {
	var files []instructionFile
	seen := map[string]bool{}
	add := func(path, content string) {
		path = filepath.Clean(path)
		if seen[path] {
			return
		}
		seen[path] = true
		files = append(files, instructionFile{path: path, content: content})
	}
	// addFirst takes the first readable file of a group: AGENTS.md stands in
	// for a missing CLAUDE.md in the same directory.
	addFirst := func(paths []string) {
		for _, path := range paths {
			if content, ok := readFile(path); ok {
				add(path, content)
				return
			}
		}
	}

	if globalDir != "" {
		global := []string{
			filepath.Join(globalDir, "AGENTS.md"),
			filepath.Join(globalDir, "CLAUDE.md"),
		}
		if homeDir != "" {
			global = append(global, filepath.Join(homeDir, ".claude", "CLAUDE.md"))
		}
		addFirst(global)
	}

	if workspace != "" {
		workspace = filepath.Clean(workspace)
		root := projectRoot(workspace)
		for dir := workspace; ; {
			addFirst([]string{
				filepath.Join(dir, "AGENTS.md"),
				filepath.Join(dir, "CLAUDE.md"),
			})
			if samePath(dir, root) {
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	return files
}

func readFile(path string) (string, bool) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return "", false
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	return string(data), true
}

func digest(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// projectRoot is the nearest directory at or above workspace with a .git
// entry, as opencode stops its instruction walk at the project root. Without
// one the workspace itself is the root.
func projectRoot(workspace string) string {
	root := workspace
	for dir := workspace; ; {
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return root
		}
		dir = parent
	}
}

func samePath(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}
