package app

import (
	"strings"

	"lingzhu/internal/assistant/agent"

	"github.com/egoist/mygo/ui"
)

// historyMove answers up/down in the composer: with a single-line draft it walks sent prompts, stashing the draft in progress.
func (a *App) historyMove(conv *agent.Conversation, up bool) (string, bool) {
	st := a.historyFor(conv.ID)
	draft := a.view.draftFor(conv).Peek()
	if st.index < 0 {
		if !up || len(st.entries) == 0 || strings.Contains(draft, "\n") {
			return "", false
		}
		st.stash = draft
		st.index = len(st.entries) - 1
		return st.entries[st.index], true
	}
	if up {
		if st.index > 0 {
			st.index--
		}
		return st.entries[st.index], true
	}
	if st.index < len(st.entries)-1 {
		st.index++
		return st.entries[st.index], true
	}
	st.index = -1
	return st.stash, true
}

// mentionItemsPeek lists suggestions for the draft without subscribing to it, for key handling.
func (a *App) mentionItemsPeek(conv *agent.Conversation) ([]string, int, bool) {
	draft := a.view.draftFor(conv).Peek()
	start, query, ok := mentionToken(draft)
	if !ok {
		return nil, 0, false
	}
	return fuzzyFiles(a.workspaceFileList(conv.Workspace), query, 8), start, true
}

// mentionItems lists suggestions for the draft as a binding reads it.
func (a *App) mentionItems(conv *agent.Conversation) []string {
	// Reading the draft signal here subscribes the calling binding to typing.
	_ = a.view.draftFor(conv).Get()
	items, _, _ := a.mentionItemsPeek(conv)
	return items
}

// mentionIndexFor returns the clamped suggestion index for a conversation.
func (a *App) mentionIndexFor(conv *agent.Conversation) int {
	items, _, _ := a.mentionItemsPeek(conv)
	if len(items) == 0 {
		return 0
	}
	if a.mentionIndex == nil {
		a.mentionIndex = map[uint64]int{}
	}
	return min(a.mentionIndex[conv.ID], len(items)-1)
}

// mentionKey handles up, down, tab and enter while suggestions show.
func (a *App) mentionKey(conv *agent.Conversation, key ui.Key) bool {
	items, _, ok := a.mentionItemsPeek(conv)
	if !ok || len(items) == 0 {
		return false
	}
	idx := a.mentionIndexFor(conv)
	switch key {
	case ui.KeyUp:
		a.setMentionIndex(conv.ID, (idx-1+len(items))%len(items))
		a.touch()
		return true
	case ui.KeyDown:
		a.setMentionIndex(conv.ID, (idx+1)%len(items))
		a.touch()
		return true
	case ui.KeyTab, ui.KeyEnter:
		a.acceptMention(conv, items[idx])
		return true
	}
	return false
}

// acceptMention replaces the draft's trailing @token with the chosen path.
func (a *App) acceptMention(conv *agent.Conversation, path string) {
	draft := a.view.draftFor(conv).Peek()
	start, _, ok := mentionToken(draft)
	if !ok {
		return
	}
	text := draft[:start] + "@" + path + " "
	conv.Draft = text
	a.view.draftFor(conv).Set(text)
	a.setMentionIndex(conv.ID, 0)
	a.saveDraftText(conv)
}

// commandItemsPeek lists slash suggestions for the draft without subscribing to it, for key handling.
func (a *App) commandItemsPeek(conv *agent.Conversation) ([]commandSuggestion, bool) {
	draft := a.view.draftFor(conv).Peek()
	query, ok := commandToken(draft)
	if !ok {
		return nil, false
	}
	return a.commandSuggestions(conv, query), true
}

// commandItems lists slash suggestions as a binding reads them.
func (a *App) commandItems(conv *agent.Conversation) []commandSuggestion {
	_ = a.view.draftFor(conv).Get()
	items, _ := a.commandItemsPeek(conv)
	return items
}

// commandIndexFor returns the clamped slash suggestion index for a conversation.
func (a *App) commandIndexFor(conv *agent.Conversation) int {
	items, _ := a.commandItemsPeek(conv)
	if len(items) == 0 {
		return 0
	}
	if a.commandIndex == nil {
		a.commandIndex = map[uint64]int{}
	}
	return min(a.commandIndex[conv.ID], len(items)-1)
}

// setCommandIndex stores a conversation's chosen slash suggestion.
func (a *App) setCommandIndex(id uint64, index int) {
	if a.commandIndex == nil {
		a.commandIndex = map[uint64]int{}
	}
	a.commandIndex[id] = index
}

// commandKey handles up, down, tab and enter while slash suggestions show.
func (a *App) commandKey(conv *agent.Conversation, key ui.Key) bool {
	items, ok := a.commandItemsPeek(conv)
	if !ok || len(items) == 0 {
		return false
	}
	idx := a.commandIndexFor(conv)
	switch key {
	case ui.KeyUp:
		a.setCommandIndex(conv.ID, (idx-1+len(items))%len(items))
		a.touch()
		return true
	case ui.KeyDown:
		a.setCommandIndex(conv.ID, (idx+1)%len(items))
		a.touch()
		return true
	case ui.KeyTab, ui.KeyEnter:
		a.acceptCommand(conv, items[idx])
		return true
	}
	return false
}

// acceptCommand runs a built-in command or completes a workspace command in the draft.
func (a *App) acceptCommand(conv *agent.Conversation, item commandSuggestion) {
	a.setCommandIndex(conv.ID, 0)
	if cmd, ok := builtinCommandByName(item.Name); ok {
		a.setDraftText(conv, "")
		conv.Draft = ""
		a.saveDraftText(conv)
		cmd.Run(a, conv)
		a.touch()
		return
	}
	text := "/" + item.Name + " "
	conv.Draft = text
	a.setDraftText(conv, text)
	a.saveDraftText(conv)
}

// commandPick accepts a slash suggestion by index.
func (a *App) commandPick(conv *agent.Conversation, index int) {
	items, _ := a.commandItemsPeek(conv)
	if index < 0 || index >= len(items) {
		return
	}
	a.acceptCommand(conv, items[index])
}

// setDraftText puts text into a conversation's composer.
func (a *App) setDraftText(conv *agent.Conversation, text string) {
	a.view.draftFor(conv).Set(text)
}

// mentionPick accepts the suggestion at index.
func (a *App) mentionPick(conv *agent.Conversation, index int) {
	items, _, ok := a.mentionItemsPeek(conv)
	if !ok || index < 0 || index >= len(items) {
		return
	}
	a.acceptMention(conv, items[index])
}
