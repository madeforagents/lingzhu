package app

import (
	"strconv"
	"strings"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/components"
	"lingzhu/internal/provider"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
)

// viewState is what the frames keep: the scroll position of each message
// list, markdown state, and the dialogs' fields. None of it outlives the
// process.
type viewState struct {
	lists map[uint64]*ui.ListState
	md    markdown.Options

	// openParts keeps which tool calls are open, by conversation, message
	// and part, so a row stays open as the view builds again.
	openParts map[string]*bool

	// scrolls keeps the output scroll of each tool call, so a running call
	// follows its end while the user can still scroll back through it.
	scrolls map[string]*ui.ScrollState

	// waitStarts holds when a streaming message first showed, by
	// conversation and message, for how long it has waited.
	waitStarts map[string]time.Time

	// draftSaves holds the pending save of each conversation's draft, so
	// typing writes the database once the user pauses rather than on every
	// key.
	draftSaves map[uint64]*draftSave

	// rows keeps the last projection of each conversation's messages, with
	// the shape it was made for, so a long conversation is not projected
	// again on every frame.
	rows map[uint64]*rowsCache

	// searchOpen shows the conversation search dialog. searchQuery is what
	// the field edits, searchSeen the query the results were last built for,
	// and searchIndex the result Enter opens.
	searchOpen  bool
	searchQuery string
	searchSeen  string
	searchIndex int
	searchMoved bool
	searchList  ui.ListState

	settingsOpen bool
	form         settingsForm

	// advanced shows a custom provider's chat and model list paths.
	advanced bool

	modelPickerOpen bool
	modelPickerConv uint64
	modelPickerRef  provider.Ref

	permissionOpen  bool
	permission      *permissionPrompt
	permissionQueue []*permissionPrompt

	questionOpen  bool
	question      *questionPrompt
	questionQueue []*questionPrompt

	appearanceOpen  bool
	preferencesOpen bool
	language        string
}

// settingsForm is the provider settings dialog's values while it is open.
type settingsForm struct {
	id         string
	preset     provider.PresetID
	name       string
	baseURL    string
	chatPath   string
	modelsPath string
	key        string
	keySet     bool
	models     []provider.Model

	loading       bool
	err           string
	isNew         bool
	confirmDelete bool
}

// draftSave is a conversation's draft waiting to be written, so typing does
// not hit the database on every key. generation marks the newest edit; a
// timer only writes the draft it was started for.
type draftSave struct {
	generation uint64
}

// rowsCache is a conversation's last row projection and the shape it was
// made for.
type rowsCache struct {
	signature uint64
	rows      []chatRow
}

// draftDelay is how long typing has to pause before the draft is written.
const draftDelay = 400 * time.Millisecond

// newViewState returns the frame state of a fresh app.
func newViewState() viewState {
	return viewState{
		lists:      map[uint64]*ui.ListState{},
		draftSaves: map[uint64]*draftSave{},
		rows:       map[uint64]*rowsCache{},
		scrolls:    map[string]*ui.ScrollState{},
	}
}

// forgetView drops what the frames kept for a conversation that is closed or
// gone, so a long session does not hold rows for conversations nobody sees.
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
	for key := range v.waitStarts {
		if strings.HasPrefix(key, prefix) {
			delete(v.waitStarts, key)
		}
	}
	delete(v.draftSaves, id)
	delete(v.rows, id)
}

// sync drops what no conversation holds anymore, as the list of a deleted
// chat.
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
	for key := range v.waitStarts {
		id, _, ok := strings.Cut(key, ":")
		if !ok {
			delete(v.waitStarts, key)
			continue
		}
		parsed, err := strconv.ParseUint(id, 10, 64)
		if err != nil || !live[parsed] {
			delete(v.waitStarts, key)
		}
	}
	for id := range v.draftSaves {
		if !live[id] {
			delete(v.draftSaves, id)
		}
	}
	for id := range v.rows {
		if !live[id] {
			delete(v.rows, id)
		}
	}
}

// listFor returns a conversation's message list, keeping it from frame to
// frame.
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

// openPart returns the open state of a tool call, shared by the frames that
// draw it and the clicks that open it.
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

// scrollFor returns the output scroll of a tool call, kept from frame to
// frame so a running call follows its end and the user can scroll back.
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

// waitStart returns when a streaming message first showed in the view.
func (v *viewState) waitStart(key string, now time.Time) time.Time {
	if v.waitStarts == nil {
		v.waitStarts = map[string]time.Time{}
	}
	start, ok := v.waitStarts[key]
	if !ok {
		start = now
		v.waitStarts[key] = start
	}
	return start
}

// View builds the window: its title bar, the conversations beside the chat.
func (a *App) View(c *ui.Context) {
	a.view.sync(a.chats)
	c.SetTheme(components.Theme(c.Theme()))
	t := c.Theme()
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		components.TitleBar(c, components.TitleBarProps{
			Title:         "Lingzhu Agent",
			Window:        a.Win,
			MinimizeLabel: a.text.WindowMinimize(),
			MaximizeLabel: a.text.WindowMaximize(),
			RestoreLabel:  a.text.WindowRestore(),
			CloseLabel:    a.text.WindowClose(),
		})
		ui.Row(c).Grow(1).Children(func() {
			a.sidebar(c)
			a.chat(c)
		})
		a.searchDialog(c)
		a.settingsDialog(c)
		a.modelPickerDialog(c)
		a.permissionDialog(c)
		a.questionDialog(c)
		a.appearanceDialog(c)
		a.preferencesDialog(c)
	})
}
