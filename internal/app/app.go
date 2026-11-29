// Package app wires Lingzhu's conversations and settings to its window. It
// holds the state the views draw and runs the actions they report; drawing
// itself lives in internal/components and in the view files here.
package app

import (
	"strings"

	"lingzhu/internal/agent"
	"lingzhu/internal/llm"
	"lingzhu/internal/locales"
	"lingzhu/internal/settings"
	"lingzhu/internal/store"

	"github.com/egoist/mygo"
)

// App is the state the window shows. Its View builds the interface from it,
// on the main thread, whenever the window needs a frame.
type App struct {
	// Win is the window the view draws into, set once NewWindow returns.
	// The title bar's buttons call it, and it is nil in tests.
	Win *mygo.Window

	// Application state: the conversations, the chosen one, the texts and
	// the settings that configure the model.
	chats       []*agent.Conversation
	selected    string
	nextID      uint64
	dataDir     string
	store       *store.Store
	settings    settings.Settings
	apiKey      string
	model       agent.Model
	text        locales.Messages
	loadErr     string
	chatErr     string
	settingsErr string

	// view is what only the frames keep: scroll positions, markdown state
	// and the dialogs' fields.
	view viewState
}

// New starts with one empty conversation, in the source language until Load
// follows the system's.
func New() *App {
	a := &App{view: newViewState()}
	a.useLanguage("")
	a.newChat()
	return a
}

// Load reads the settings and the API key, and configures the model. Call
// it before the window shows; errors wait in the settings dialog.
func (a *App) Load() {
	a.useLanguage(mygo.App.Locale())
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		a.loadErr = a.text.ErrDataDir() + err.Error()
	} else {
		a.dataDir = dir
	}
	if a.dataDir != "" {
		if err := a.openStore(); err != nil {
			a.loadErr = a.text.ErrOpenStore() + err.Error()
		}
	}
	if a.store != nil {
		s, err := a.store.LoadSettings()
		if err != nil {
			a.loadErr = a.text.ErrLoadSettings() + err.Error()
		}
		a.settings = s
	}
	key, err := settings.LoadKey()
	if err != nil {
		a.loadErr = a.text.ErrLoadKey() + err.Error()
	}
	a.apiKey = key
	a.loadChats()
	a.configure()
}

// openStore opens the SQLite database once.
func (a *App) openStore() error {
	if a.store != nil {
		return nil
	}
	s, err := store.Open(a.dataDir)
	if err != nil {
		return err
	}
	a.store = s
	return nil
}

// Close closes the database.
func (a *App) Close() {
	if a.store != nil {
		_ = a.store.Close()
		a.store = nil
	}
}

// useLanguage shows the interface in tag, source for empty, and marks the
// preference the language dialog shows.
func (a *App) useLanguage(tag string) {
	a.text = locales.In(tag)
	a.view.language = preferredLanguage(tag)
}

// setLanguage shows the interface in tag and remembers it for the next
// launches.
func (a *App) setLanguage(tag string) {
	a.useLanguage(tag)
	a.configure()
	if a.Win != nil {
		mygo.App.SetLocale(tag)
	}
}

// preferredLanguage is the language of the two the app ships that tag
// reads best.
func preferredLanguage(tag string) string {
	if strings.HasPrefix(tag, "zh") || tag == "" {
		return "zh-Hans"
	}
	return "en"
}

// configure makes the client the settings and the key describe, or the
// demo when they are incomplete. The client says its errors in the
// interface's language as it is now, so a language change makes it anew.
func (a *App) configure() {
	a.model = nil
	if a.settings.BaseURL == "" || a.settings.Model == "" {
		return
	}
	text := a.text
	a.model = llm.New(a.settings.BaseURL, a.settings.Model, a.apiKey, llm.ErrorText{
		Status: text.ModelStatus,
		Parse:  func(err error) string { return text.ModelParse(err.Error()) },
		Server: text.ModelServer,
		Read:   func(err error) string { return text.ModelRead(err.Error()) },
	})
}

// modelFor returns what answers the next message: the configured model, or
// the demo reply in the interface's language.
func (a *App) modelFor() agent.Model {
	if a.model != nil {
		return a.model
	}
	return agent.Demo{Reply: a.text.DemoReply()}
}

// modeLabel names what answers: the model, or the local demo.
func (a *App) modeLabel() string {
	if a.settings.Model != "" {
		return a.settings.Model
	}
	return a.text.DemoMode()
}

// postFor returns how a conversation's replies reach the view, saving them
// once one is whole.
func (a *App) postFor(conv *agent.Conversation) func(func()) {
	update := a.post()
	if update == nil {
		return nil
	}
	return func(f func()) {
		update(func() {
			f()
			if !conv.Streaming() {
				a.saveChats()
			}
		})
	}
}

// post returns how a reply reaches the view: through the window when there
// is one, and at once in tests.
func (a *App) post() func(func()) {
	if a.Win == nil {
		return nil
	}
	return a.Win.Update
}
