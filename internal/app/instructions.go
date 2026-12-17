package app

import (
	"sort"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/workspace/instructions"

	"github.com/egoist/mygo"
)

// preloadInstructions reads the saved conversations' instructions at startup, then starts their watches once the app can take them.
func (a *App) preloadInstructions() {
	cache := a.instr
	if cache == nil {
		return
	}
	seen := map[string]bool{}
	var workspaces []string
	for _, conv := range a.chats {
		if conv.Workspace == "" || seen[conv.Workspace] {
			continue
		}
		seen[conv.Workspace] = true
		workspaces = append(workspaces, conv.Workspace)
	}
	if len(workspaces) == 0 {
		return
	}
	mygo.App.WhenReady(func() {
		for _, workspace := range workspaces {
			cache.Watch(workspace)
		}
	})
}

// instructionSnapshot returns the cached instructions for a conversation's workspace. The model loop calls it before every step; only a watch event makes the cache read the files again.
func (a *App) instructionSnapshot(conv *agent.Conversation) agent.InstructionSnapshot {
	if a.instr == nil {
		return agent.InstructionSnapshot{}
	}
	snapshot := a.instr.Snapshot(conv.Workspace)
	return agent.InstructionSnapshot{
		Text:    snapshot.Text,
		Digests: snapshot.Digests,
	}
}

// instructionNotice names the instruction files that changed, relative to the workspace where possible.
func (a *App) instructionNotice(workspace string, change agent.InstructionChange) string {
	paths := make([]string, 0, len(change.Added)+len(change.Changed)+len(change.Removed))
	paths = append(paths, change.Added...)
	paths = append(paths, change.Changed...)
	paths = append(paths, change.Removed...)
	sort.Strings(paths)
	labels := make([]string, 0, len(paths))
	for _, path := range paths {
		labels = append(labels, instructions.RelativeLabel(workspace, path))
	}
	return a.text.InstructionsUpdated(strings.Join(labels, ", "))
}

// toolCatalogNotice names deferred MCP tools that appeared, changed or went away since the last step.
func (a *App) toolCatalogNotice(change agent.ToolCatalogChange) string {
	var parts []string
	if len(change.Added) > 0 {
		parts = append(parts, a.text.ToolCatalogAdded(strings.Join(change.Added, ", ")))
	}
	if len(change.Changed) > 0 {
		parts = append(parts, a.text.ToolCatalogChanged(strings.Join(change.Changed, ", ")))
	}
	if len(change.Removed) > 0 {
		parts = append(parts, a.text.ToolCatalogRemoved(strings.Join(change.Removed, ", ")))
	}
	if len(parts) == 0 {
		return ""
	}
	return a.text.ToolCatalogUpdated(strings.Join(parts, "; "))
}
