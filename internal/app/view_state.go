package app

import (
	"strconv"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/workspace/openapp"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// viewState is what the view keeps across changes: drafts, scroll positions, markdown state, and the dialogs' fields.
type viewState struct {
	// rev wakes the bindings that read the app's plain state.
	rev *ui.Signal[uint64]
	// selectedSig is the sidebar's choice, kept in step with selected.
	selectedSig *ui.Signal[string]

	// drafts holds each conversation's composer text.
	drafts map[uint64]*ui.Signal[string]

	md markdown.Options

	// openParts keeps which tool calls are open, by conversation, message and part.
	openParts map[string]*ui.Signal[bool]

	// scrolls keeps the output scroll of each tool call.
	scrolls map[string]*ui.ScrollState

	// rows keeps the last projection of each conversation's messages, with the shape it was made for.
	rows map[uint64]*rowsCache

	// chatList is the message list the last chat view made.
	chatList *ui.ListElement[viewmodel.Row, any]
	// chatScrolls keeps each conversation's timeline place, so switching back lands where it was left.
	chatScrolls map[uint64]*ui.ScrollState
	// find holds the in-chat find bar's state.
	findOpen  *ui.Signal[bool]
	findQuery *ui.Signal[string]
	findIndex *ui.Signal[int]

	// copied names the copy control that just copied, and copiedToken orders the clears so only the newest one wins.
	copied      string
	copiedToken uint64

	search      searchView
	settings    settingsView
	mcp         mcpView
	modelPicker modelPickerView
	openApp     openAppView
	background  map[uint64]*ui.Signal[bool]

	appearanceOpen  *ui.Signal[bool]
	preferencesOpen *ui.Signal[bool]
	permissionOpen  *ui.Signal[bool]
	questionOpen    *ui.Signal[bool]
	questionCustom  *ui.Signal[string]
	secretOpen      *ui.Signal[bool]
	secretValue     *ui.Signal[string]
	secretReveal    *ui.Signal[bool]
	secretSeen      *secretPrompt
	// theme is the appearance theme's name, watched by the window root.
	theme *ui.Signal[string]
	// rename holds the rename dialog's open state, draft and conversation.
	rename      *ui.Signal[bool]
	renameDraft *ui.Signal[string]
	renameID    uint64
}

// touch wakes the bindings that read the app's state.
func (a *App) touch() {
	if a.closed {
		return
	}
	a.view.sync(a.chats)
	a.view.rev.Update(func(n uint64) uint64 { return n + 1 })
}

// setDraftText puts text into a conversation's composer field.
func (a *App) setDraftText(conv *agent.Conversation, text string) {
	a.view.draftFor(conv).Set(text)
}

// rowsCache is a conversation's last row projection and the shape it was made for.
type rowsCache struct {
	signature uint64
	rows      []viewmodel.Row
}

// newViewState returns the view state of a fresh app.
func newViewState() viewState {
	return viewState{
		rev:             ui.NewSignal(uint64(0)),
		selectedSig:     ui.NewSignal(""),
		drafts:          map[uint64]*ui.Signal[string]{},
		rows:            map[uint64]*rowsCache{},
		scrolls:         map[string]*ui.ScrollState{},
		openParts:       map[string]*ui.Signal[bool]{},
		background:      map[uint64]*ui.Signal[bool]{},
		openApp:         openAppView{current: openapp.VSCode, menu: ui.NewSignal(false)},
		chatScrolls:     map[uint64]*ui.ScrollState{},
		findOpen:        ui.NewSignal(false),
		findQuery:       ui.NewSignal(""),
		findIndex:       ui.NewSignal(0),
		appearanceOpen:  ui.NewSignal(false),
		preferencesOpen: ui.NewSignal(false),
		permissionOpen:  ui.NewSignal(false),
		questionOpen:    ui.NewSignal(false),
		questionCustom:  ui.NewSignal(""),
		secretOpen:      ui.NewSignal(false),
		secretValue:     ui.NewSignal(""),
		secretReveal:    ui.NewSignal(false),
		theme:           ui.NewSignal(""),
		rename:          ui.NewSignal(false),
		renameDraft:     ui.NewSignal(""),
		search:          newSearchView(),
		modelPicker:     newModelPickerView(),
		settings:        newSettingsView(),
		mcp:             newMCPView(),
	}
}

// forgetView drops what the view kept for a conversation that is closed or gone.
func (v *viewState) forget(id uint64) {
	delete(v.drafts, id)
	delete(v.background, id)
	prefix := strconv.FormatUint(id, 10) + ":"
	for key := range v.openParts {
		if strings.HasPrefix(key, prefix) {
			delete(v.openParts, key)
		}
	}
	for key := range v.scrolls {
		if strings.HasPrefix(key, prefix) {
			delete(v.scrolls, key)
		}
	}
	delete(v.rows, id)
	delete(v.chatScrolls, id)
}

// chatScroll returns a conversation's timeline scroll state.
func (v *viewState) chatScroll(id uint64) *ui.ScrollState {
	if v.chatScrolls == nil {
		v.chatScrolls = map[uint64]*ui.ScrollState{}
	}
	scroll := v.chatScrolls[id]
	if scroll == nil {
		scroll = ui.NewScrollState()
		v.chatScrolls[id] = scroll
	}
	return scroll
}

// forgetChatView drops the view state of a conversation the app closed.
func (a *App) forgetChatView(id uint64) {
	a.view.forget(id)
}

// sync drops what no conversation holds anymore, as the list of a deleted chat.
func (v *viewState) sync(chats []*agent.Conversation) {
	live := make(map[uint64]bool, len(chats))
	for _, conv := range chats {
		live[conv.ID] = true
	}
	for id := range v.drafts {
		if !live[id] {
			delete(v.drafts, id)
		}
	}
	for id := range v.background {
		if !live[id] {
			delete(v.background, id)
		}
	}
	for key := range v.openParts {
		id, _, ok := strings.Cut(key, ":")
		if !ok {
			delete(v.openParts, key)
			continue
		}
		parsed, err := strconv.ParseUint(id, 10, 64)
		if err != nil || !live[parsed] {
			delete(v.openParts, key)
		}
	}
	for key := range v.scrolls {
		id, _, ok := strings.Cut(key, ":")
		if !ok {
			delete(v.scrolls, key)
			continue
		}
		parsed, err := strconv.ParseUint(id, 10, 64)
		if err != nil || !live[parsed] {
			delete(v.scrolls, key)
		}
	}
	for id := range v.rows {
		if !live[id] {
			delete(v.rows, id)
		}
	}
	for id := range v.chatScrolls {
		if !live[id] {
			delete(v.chatScrolls, id)
		}
	}
}

// draftFor returns a conversation's composer text.
func (v *viewState) draftFor(conv *agent.Conversation) *ui.Signal[string] {
	if v.drafts == nil {
		v.drafts = map[uint64]*ui.Signal[string]{}
	}
	draft := v.drafts[conv.ID]
	if draft == nil {
		draft = ui.NewSignal(conv.Draft)
		v.drafts[conv.ID] = draft
	}
	return draft
}

// openPart returns the open state of a tool call, shared by the rows that draw it and the clicks that open it.
func (v *viewState) openPart(key string) *ui.Signal[bool] {
	if v.openParts == nil {
		v.openParts = map[string]*ui.Signal[bool]{}
	}
	open := v.openParts[key]
	if open == nil {
		open = ui.NewSignal(false)
		v.openParts[key] = open
	}
	return open
}

// scrollFor returns the output scroll of a tool call, kept so a running call follows its end and the user can scroll back.
func (v *viewState) scrollFor(key string) *ui.ScrollState {
	if v.scrolls == nil {
		v.scrolls = map[string]*ui.ScrollState{}
	}
	scroll := v.scrolls[key]
	if scroll == nil {
		scroll = ui.NewScrollState()
		v.scrolls[key] = scroll
	}
	return scroll
}

// backgroundFor returns a conversation's background tasks panel state.
func (v *viewState) backgroundFor(id uint64) *ui.Signal[bool] {
	if v.background == nil {
		v.background = map[uint64]*ui.Signal[bool]{}
	}
	open := v.background[id]
	if open == nil {
		open = ui.NewSignal(false)
		v.background[id] = open
	}
	return open
}

// modelPickerView is the model picker's state.
