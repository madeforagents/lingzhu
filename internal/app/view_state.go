package app

import (
	"strconv"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/ui/views"
	"lingzhu/internal/workspace/openapp"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// viewState is what the frames keep: the scroll position of each message list, markdown state, and the dialogs' fields. None of it outlives the process.
type viewState struct {
	lists map[uint64]*ui.ListState
	md    markdown.Options

	// openParts keeps which tool calls are open, by conversation, message and part, so a row stays open as the view builds again.
	openParts map[string]*bool

	// scrolls keeps the output scroll of each tool call, so a running call follows its end while the user can still scroll back through it.
	scrolls map[string]*ui.ScrollState

	// rows keeps the last projection of each conversation's messages, with the shape it was made for, so a long conversation is not projected again on every frame.
	rows map[uint64]*rowsCache

	// chatScroll holds where the message list and its last row showed last frame, to tell how far the end is below the view.
	chatScroll views.ChatScroll

	// dockHeight is the space the floating composer and its chips took last frame, which the list reserves at its end.
	dockHeight float32

	// copied names the copy control that just copied, and copiedToken orders the clears so only the newest one wins.
	copied      string
	copiedToken uint64

	search      searchView
	settings    settingsView
	modelPicker modelPickerView
	openApp     openAppView
	background  views.BackgroundState

	appearanceOpen  bool
	preferencesOpen bool
}

// rowsCache is a conversation's last row projection and the shape it was made for.
type rowsCache struct {
	signature uint64
	rows      []viewmodel.Row
}

// newViewState returns the frame state of a fresh app.
func newViewState() viewState {
	return viewState{
		lists:   map[uint64]*ui.ListState{},
		rows:    map[uint64]*rowsCache{},
		scrolls: map[string]*ui.ScrollState{},
		openApp: openAppView{current: openapp.VSCode},
	}
}

// forgetView drops what the frames kept for a conversation that is closed or gone, so a long session does not hold rows for conversations nobody sees.
func (v *viewState) forget(id uint64) {
	delete(v.lists, id)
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
}

// forgetChatView drops the frame state of a conversation the app closed.
func (a *App) forgetChatView(id uint64) {
	a.view.forget(id)
}

// sync drops what no conversation holds anymore, as the list of a deleted chat.
func (v *viewState) sync(chats []*agent.Conversation) {
	live := make(map[uint64]bool, len(chats))
	for _, conv := range chats {
		live[conv.ID] = true
	}
	for id := range v.lists {
		if !live[id] {
			delete(v.lists, id)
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
}

// listFor returns a conversation's message list, keeping it from frame to frame.
func (v *viewState) listFor(id uint64) *ui.ListState {
	if v.lists == nil {
		v.lists = map[uint64]*ui.ListState{}
	}
	list := v.lists[id]
	if list == nil {
		list = &ui.ListState{}
		v.lists[id] = list
	}
	return list
}

// openPart returns the open state of a tool call, shared by the frames that draw it and the clicks that open it.
func (v *viewState) openPart(key string) *bool {
	if v.openParts == nil {
		v.openParts = map[string]*bool{}
	}
	open := v.openParts[key]
	if open == nil {
		open = new(bool)
		v.openParts[key] = open
	}
	return open
}

// scrollFor returns the output scroll of a tool call, kept from frame to frame so a running call follows its end and the user can scroll back.
func (v *viewState) scrollFor(key string) *ui.ScrollState {
	if v.scrolls == nil {
		v.scrolls = map[string]*ui.ScrollState{}
	}
	scroll := v.scrolls[key]
	if scroll == nil {
		scroll = &ui.ScrollState{}
		v.scrolls[key] = scroll
	}
	return scroll
}
