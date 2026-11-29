package app

import (
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"lingzhu/internal/agent"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// defaultWorkspaceName is the folder conversations use until the user picks
// another.
const defaultWorkspaceName = "默认工作区"

// maxRecentWorkspaces is how many picked folders the workspace menu keeps.
const maxRecentWorkspaces = 8

// initDefaultWorkspace makes the default folder and points conversations
// that never chose one at the folder they used last, or at it.
func (a *App) initDefaultWorkspace() {
	docs, err := mygo.App.Path(mygo.PathDocuments)
	if err != nil || docs == "" {
		a.chatErr = a.text.ErrWorkspace() + "documents folder is unavailable"
		return
	}
	start := filepath.Join(docs, defaultWorkspaceName)
	if len(a.recentWorkspaces) > 0 {
		if last := filepath.Clean(a.recentWorkspaces[0]); isDir(last) {
			start = last
		}
	}
	a.setDefaultWorkspace(start)
	a.seedRecentWorkspaces()
}

// setDefaultWorkspace remembers dir as the default workspace and fills the
// conversations that have none.
func (a *App) setDefaultWorkspace(dir string) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		a.chatErr = a.text.ErrWorkspace() + err.Error()
		return
	}
	a.defaultWorkspace = dir
	changed := false
	for _, conv := range a.chats {
		if conv.Workspace == "" {
			conv.Workspace = dir
			changed = true
		}
	}
	if changed {
		a.saveChats()
	}
}

// loadRecentWorkspaces reads the folders the workspace menu lists.
func (a *App) loadRecentWorkspaces() {
	if a.store == nil {
		return
	}
	paths, err := a.store.LoadRecentWorkspaces()
	if err != nil {
		a.chatErr = a.text.ErrLoadWorkspaces() + err.Error()
		return
	}
	a.recentWorkspaces = paths
}

// seedRecentWorkspaces adds the folders the open conversations use to the
// ones saved, so the menu lists them before a choice is saved again.
func (a *App) seedRecentWorkspaces() {
	recent := append([]string(nil), a.recentWorkspaces...)
	seen := map[string]bool{}
	for _, path := range recent {
		seen[pathKey(path)] = true
	}
	add := func(path string) {
		if path == "" || path == "." || seen[pathKey(path)] {
			return
		}
		seen[pathKey(path)] = true
		recent = append(recent, filepath.Clean(path))
	}
	byRecency := append([]*agent.Conversation(nil), a.chats...)
	sort.SliceStable(byRecency, func(i, j int) bool {
		return byRecency[i].UpdatedAt.After(byRecency[j].UpdatedAt)
	})
	for _, conv := range byRecency {
		add(conv.Workspace)
	}
	add(a.defaultWorkspace)
	a.recentWorkspaces = recent
}

// rememberWorkspace puts path first in the folders the workspace menu
// lists, saving it for the next launches.
func (a *App) rememberWorkspace(path string) {
	path = filepath.Clean(path)
	if path == "" || path == "." {
		return
	}
	recent := []string{path}
	for _, p := range a.recentWorkspaces {
		if !samePath(p, path) {
			recent = append(recent, p)
		}
	}
	if len(recent) > maxRecentWorkspaces {
		recent = recent[:maxRecentWorkspaces]
	}
	a.recentWorkspaces = recent
	if a.dataDir == "" {
		return
	}
	if err := a.openStore(); err != nil {
		a.chatErr = a.text.ErrSaveWorkspaces() + err.Error()
		return
	}
	if err := a.store.SaveRecentWorkspaces(recent); err != nil {
		a.chatErr = a.text.ErrSaveWorkspaces() + err.Error()
	}
}

// chooseWorkspace points conv at path and remembers it as the latest.
func (a *App) chooseWorkspace(conv *agent.Conversation, path string) {
	path = filepath.Clean(path)
	if path == "" || path == "." {
		return
	}
	conv.Workspace = path
	a.defaultWorkspace = path
	a.saveChats()
	a.rememberWorkspace(path)
}

// workspaceMenu lists the folders the user worked in, newest first, and
// opens the system's picker for another.
func (a *App) workspaceMenu(conv *agent.Conversation) func(*ui.Menu) {
	return func(m *ui.Menu) {
		m.MaxWidth(360)
		for _, path := range a.recentWorkspaces {
			item := m.Item(workspaceName(path)).ID(path).Subtitle(path)
			if item.Radio(samePath(conv.Workspace, path)).Chosen() {
				a.chooseWorkspace(conv, path)
			}
		}
		if len(a.recentWorkspaces) > 0 {
			m.Separator()
		}
		if m.Item(a.text.AddWorkspace()).Chosen() {
			a.pickWorkspace(conv)
		}
	}
}

// workspaceName is the folder a chip or menu row names.
func workspaceName(path string) string {
	clean := filepath.Clean(path)
	name := filepath.Base(clean)
	if name == "" || name == "." || name == string(filepath.Separator) {
		return clean
	}
	return name
}

// samePath reports whether a and b name the same folder.
func samePath(a, b string) bool {
	return pathKey(a) == pathKey(b)
}

// pathKey is a path that compares equal to the same folder's other spellings
// on this system.
func pathKey(path string) string {
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		return strings.ToLower(path)
	}
	return path
}

// isDir reports whether path is an existing folder.
func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
