package app

import (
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

// newViewState returns the frame state of a fresh app.
func newViewState() viewState {
	return viewState{lists: map[uint64]*ui.ListState{}}
}

// sync drops what no conversation holds anymore, as the list of a deleted
// chat.
func (v *viewState) sync(chats []*agent.Conversation) {
	for id := range v.lists {
		live := false
		for _, conv := range chats {
			if conv.ID == id {
				live = true
				break
			}
		}
		if !live {
			delete(v.lists, id)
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
		a.appearanceDialog(c)
		a.preferencesDialog(c)
	})
}
