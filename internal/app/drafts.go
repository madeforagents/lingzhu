package app

import (
	"time"

	"lingzhu/internal/assistant/agent"
)

// draftDelay is how long typing has to pause before the draft is written.
const draftDelay = 400 * time.Millisecond

// draftSave is a conversation's draft waiting to be written. generation marks the newest edit; a timer only writes the draft it was started for.
type draftSave struct {
	generation uint64
}

// setDraft records text as a conversation's composer draft and updates its field.
func (a *App) setDraft(conv *agent.Conversation, text string) {
	conv.Draft = text
	a.setDraftText(conv, text)
}

// saveDraftText saves a conversation's composer text after typing pauses, so a fast typist writes once.
func (a *App) saveDraftText(conv *agent.Conversation) {
	if a.dataDir == "" {
		return
	}
	pending := a.drafts[conv.ID]
	if pending == nil {
		pending = &draftSave{}
		a.drafts[conv.ID] = pending
	}
	pending.generation++
	generation := pending.generation
	time.AfterFunc(draftDelay, func() {
		a.update(func() {
			if a.closed || a.drafts[conv.ID] != pending || pending.generation != generation {
				return
			}
			delete(a.drafts, conv.ID)
			a.writeDraft(conv)
		})
	})
}

// dropDraftSave forgets a draft waiting to be written, as closing its conversation does.
func (a *App) dropDraftSave(id uint64) {
	if pending := a.drafts[id]; pending != nil {
		pending.generation++
		delete(a.drafts, id)
	}
}

// flushDrafts writes every draft still waiting to be written, as closing the window does before the database goes.
func (a *App) flushDrafts() {
	for id, pending := range a.drafts {
		pending.generation++
		delete(a.drafts, id)
		if conv := a.conversation(id); conv != nil {
			a.writeDraft(conv)
		}
	}
}

// writeDraft stores a conversation's composer text now.
func (a *App) writeDraft(conv *agent.Conversation) {
	if err := a.openStore(); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
		return
	}
	position := 0
	for i, c := range a.chats {
		if c == conv {
			position = i
			break
		}
	}
	if err := a.store.SaveDraftText(conv, position); err != nil {
		a.chatErr = a.text.ErrSaveChats() + err.Error()
	}
}
