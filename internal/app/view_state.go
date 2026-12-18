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

// viewScope names the part of the interface a change wakes.
type viewScope uint16

const (
	scopeChat viewScope = 1 << iota
	scopeTimeline
	scopeSidebar
	scopeSettings
	scopeMCP
	scopePreferences
	scopePermission
	scopeQuestion
	scopeSecret
	scopeCopy
	scopeConversation = scopeChat | scopeTimeline
	scopeAll          = scopeConversation | scopeSidebar | scopeSettings | scopeMCP | scopePreferences | scopePermission | scopeQuestion | scopeSecret | scopeCopy
)

// promptViewState holds the fields the permission, question and secret dialogs show.
type promptViewState struct {
	permissionOpen *ui.Signal[bool]
	questionOpen   *ui.Signal[bool]
	questionCustom *ui.Signal[string]
	secretOpen     *ui.Signal[bool]
	secretValue    *ui.Signal[string]
	secretReveal   *ui.Signal[bool]
	secretSeen     *secretPrompt
}

// viewState is what the view keeps across changes: drafts, scroll positions, markdown state, and the dialogs' fields.
type viewState struct {
	// language rebuilds the interface's wording when it changes.
	language *ui.Signal[string]
	// Each revision wakes only the bindings that read that part of the app.
	chatRev        *ui.Signal[uint64]
	timelineRev    *ui.Signal[uint64]
	contentRev     *ui.Signal[uint64]
	sidebarRev     *ui.Signal[uint64]
	settingsRev    *ui.Signal[uint64]
	mcpRev         *ui.Signal[uint64]
	preferencesRev *ui.Signal[uint64]
	permissionRev  *ui.Signal[uint64]
	questionRev    *ui.Signal[uint64]
	secretRev      *ui.Signal[uint64]
	copyRev        *ui.Signal[uint64]
	// selectedSig is the sidebar's choice, kept in step with selected.
	selectedSig *ui.Signal[string]

	// drafts holds each conversation's composer text.
	drafts map[uint64]*ui.Signal[string]

	md markdown.Options

	// openParts keeps which tool calls are open, by conversation, message and part.
	openParts map[string]*ui.Signal[bool]

	// scrolls keeps the output scroll of each tool call.
	scrolls map[string]*ui.ScrollState

	// rows holds each conversation's incremental timeline projection.
	rows map[uint64]*rowsCache
	// messageRevs wakes the bindings of one message when its content changes in place.
	messageRevs map[messageKey]*ui.Signal[uint64]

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
	// promptViewState holds the permission, question and secret dialog state.
	promptViewState
	// theme is the appearance theme's name, watched by the window root.
	theme *ui.Signal[string]
	// rename holds the rename dialog's open state, draft and conversation.
	rename      *ui.Signal[bool]
	renameDraft *ui.Signal[string]
	renameID    uint64
}

// setViewLanguage switches the interface's wording, rebuilding the views that carry it.
func (a *App) setViewLanguage(language string) {
	a.view.language.Set(language)
}

// touch wakes every scoped view, as a direct state change in a test does.
func (a *App) touch() {
	a.touchScopes(scopeAll)
}

// touchScopes wakes the interface areas in scopes and drops state of conversations that are gone.
func (a *App) touchScopes(scopes viewScope) {
	if a.closed || scopes == 0 {
		return
	}
	if scopes&scopeSidebar != 0 {
		a.view.sync(a.chats)
	}
	if scopes&scopeTimeline != 0 {
		content, structural := a.syncTimeline()
		if content {
			bumpSignal(a.view.contentRev)
		}
		if structural {
			bumpSignal(a.view.timelineRev)
			scopes |= scopeChat
		}
	}
	bump := func(sig *ui.Signal[uint64]) {
		bumpSignal(sig)
	}
	if scopes&scopeChat != 0 {
		bump(a.view.chatRev)
	}
	if scopes&scopeSidebar != 0 {
		bump(a.view.sidebarRev)
	}
	if scopes&scopeSettings != 0 {
		bump(a.view.settingsRev)
	}
	if scopes&scopeMCP != 0 {
		bump(a.view.mcpRev)
	}
	if scopes&scopePreferences != 0 {
		bump(a.view.preferencesRev)
	}
	if scopes&scopePermission != 0 {
		bump(a.view.permissionRev)
	}
	if scopes&scopeQuestion != 0 {
		bump(a.view.questionRev)
	}
	if scopes&scopeSecret != 0 {
		bump(a.view.secretRev)
	}
	if scopes&scopeCopy != 0 {
		bump(a.view.copyRev)
	}
}

// bumpSignal advances a revision signal by one.
func bumpSignal(sig *ui.Signal[uint64]) {
	sig.Set(sig.Peek() + 1)
}

// messageRev returns the signal that wakes one message's content bindings.
func (v *viewState) messageRev(convID, messageID uint64) *ui.Signal[uint64] {
	key := messageKey{convID: convID, messageID: messageID}
	sig := v.messageRevs[key]
	if sig == nil {
		sig = ui.NewSignal(uint64(0))
		v.messageRevs[key] = sig
	}
	return sig
}

// setDraftText puts text into a conversation's composer field.
func (a *App) setDraftText(conv *agent.Conversation, text string) {
	a.view.draftFor(conv).Set(text)
}

// messageKey names one message in one conversation.
type messageKey struct {
	convID    uint64
	messageID uint64
}

// rowsCache is a conversation's incremental timeline projection.
type rowsCache struct {
	projection viewmodel.Projection
}

// newViewState returns the view state of a fresh app.
func newViewState() viewState {
	return viewState{
		language:        ui.NewSignal(""),
		chatRev:         ui.NewSignal(uint64(0)),
		timelineRev:     ui.NewSignal(uint64(0)),
		contentRev:      ui.NewSignal(uint64(0)),
		sidebarRev:      ui.NewSignal(uint64(0)),
		settingsRev:     ui.NewSignal(uint64(0)),
		mcpRev:          ui.NewSignal(uint64(0)),
		preferencesRev:  ui.NewSignal(uint64(0)),
		permissionRev:   ui.NewSignal(uint64(0)),
		questionRev:     ui.NewSignal(uint64(0)),
		secretRev:       ui.NewSignal(uint64(0)),
		copyRev:         ui.NewSignal(uint64(0)),
		selectedSig:     ui.NewSignal(""),
		drafts:          map[uint64]*ui.Signal[string]{},
		rows:            map[uint64]*rowsCache{},
		messageRevs:     map[messageKey]*ui.Signal[uint64]{},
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
	for key := range v.messageRevs {
		if key.convID == id {
			delete(v.messageRevs, key)
		}
	}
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
	for key := range v.messageRevs {
		if !live[key.convID] {
			delete(v.messageRevs, key)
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
