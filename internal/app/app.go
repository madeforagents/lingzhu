// Package app wires Lingzhu's conversations, providers and settings to its window.
package app

import (
	"sync"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/convqueue"
	"lingzhu/internal/assistant/pending"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/locales"
	"lingzhu/internal/storage/credentials"
	"lingzhu/internal/storage/store"
	"lingzhu/internal/workspace/instructions"
	"lingzhu/internal/workspace/job"
	"lingzhu/internal/workspace/tool"

	"github.com/egoist/mygo"
)

// App is the state the window shows. Its View builds the interface from it, on the main thread, whenever the window needs a frame.
type App struct {
	// Win is the window the view draws into, set once NewWindow returns. The title bar's buttons call it, and it is nil in tests.
	Win *mygo.Window

	// Application state: the conversations, the chosen one, the providers and the API keys.
	chats    []*agent.Conversation
	selected string
	nextID   uint64
	dataDir  string
	store    *store.Store
	// instr caches each workspace's AGENTS.md files and watches them.
	instr      *instructions.Cache
	providers  []provider.Config
	keys       map[string]string
	rulesMu    sync.Mutex
	savedRules []permission.Rule
	// queues holds queued prompts, steers and background notices by conversation.
	queues *convqueue.Queue
	// jobs runs shell commands in the background and reports each one to its conversation.
	jobs *job.Manager
	// permission and question hold the requests waiting for the user, one at a time.
	permission pending.Queue[permissionPrompt]
	question   pending.Queue[questionPrompt]
	// drafts holds each conversation's pending draft write.
	drafts map[uint64]*draftSave
	// outputs caches the full tool outputs the views read, so a frame does not query the database for each.
	outputs map[string]string
	// defaultWorkspace is where conversations without a choice start.
	defaultWorkspace string
	// recentWorkspaces are the folders the workspace menu lists, newest first.
	recentWorkspaces []string
	// lastModel is the model the user chose last, which conversations without one start from.
	lastModel provider.Ref
	// timelineStyle folds a run of tool calls into one row, or lists reads and file changes on rows of their own.
	timelineStyle string
	// permissionAnswer answers requests without a window, as tests do.
	permissionAnswer func(permission.Request) permission.Decision
	// questionAnswer answers the question tool without a window, as tests do.
	questionAnswer func([]tool.QuestionPrompt) ([][]string, error)
	text           locales.Messages
	language       string
	lister         modelLister
	// modelTimer refreshes the providers' model lists periodically.
	modelTimer *time.Timer
	// catalog holds the catalog's reasoning metadata, and catalogTimer refreshes it. catalogETag, catalogDigest and catalogUpdatedAt decide whether a fetched body is new.
	catalog          *provider.Catalog
	catalogETag      string
	catalogDigest    string
	catalogUpdatedAt time.Time
	catalogTimer     *time.Timer
	catalogFetch     catalogFetcher
	catalogMu        sync.Mutex
	loadErr          string
	chatErr          string
	settingsErr      string
	closed           bool

	// view is what only the frames keep: scroll positions, markdown state and the dialogs' fields.
	view viewState
}

// New starts with one empty conversation, in the source language until Load follows the system's.
func New() *App {
	a := &App{
		view:          newViewState(),
		keys:          map[string]string{},
		lister:        newLister(),
		catalogFetch:  fetchCatalog,
		drafts:        map[uint64]*draftSave{},
		outputs:       map[string]string{},
		timelineStyle: timelineGrouped,
	}
	a.queues = convqueue.NewQueue(a.send, a.wake, a.saveChats, a.conversation, func() bool { return a.closed })
	a.jobs = job.NewManager(nil, a.backgroundDone)
	a.useLanguage("")
	a.newChat()
	return a
}

// Load reads the providers, the conversations and the API keys. Call it before the window shows; errors wait in the settings dialog.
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
		a.jobs = job.NewManager(a.store, a.backgroundDone)
		a.jobs.Recover()
	}
	if a.instr == nil {
		a.instr = instructions.NewCache(a.dataDir)
	}
	if a.store != nil {
		a.loadProviderState()
		a.loadRecentWorkspaces()
		a.loadTimelineStyle()
	}
	a.loadCatalog()
	a.cleanToolOutput()
	a.loadChats()
	a.initDefaultWorkspace()
	a.preloadInstructions()
}

// loadProviderState reads the configured providers and the API keys.
func (a *App) loadProviderState() {
	providers, err := a.store.LoadProviders()
	if err != nil {
		a.loadErr = a.text.ErrLoadSettings() + err.Error()
		return
	}
	a.providers = providers
	a.loadLastModel()
	for _, cfg := range providers {
		key, err := credentials.LoadKey(cfg.ID)
		if err != nil {
			a.loadErr = a.text.ErrLoadKey() + err.Error()
			continue
		}
		if key != "" {
			a.keys[cfg.ID] = key
		}
	}
	rules, err := a.store.LoadPermissionRules()
	if err != nil {
		a.loadErr = a.text.ErrLoadSettings() + err.Error()
		return
	}
	a.savedRules = rules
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

// Focus brings the window to the front, as a second launch does.
func (a *App) Focus() {
	if a.Win == nil {
		return
	}
	a.Win.Show()
	a.Win.Restore()
	a.Win.Focus()
}

// Close stops late background updates and closes the database.
func (a *App) Close() {
	a.stopModelRefresh()
	a.stopCatalogRefresh()
	a.flushDrafts()
	if a.instr != nil {
		a.instr.Close()
	}
	a.closed = true
	if a.jobs != nil {
		a.jobs.Close()
	}
	if a.store != nil {
		_ = a.store.Close()
		a.store = nil
	}
}

// postFor returns how a conversation's replies reach the view. Nothing reaches a closed app, so a reply that lands after the window went away cannot touch the state.
func (a *App) postFor() func(func()) {
	update := a.post()
	if update == nil {
		return nil
	}
	return func(f func()) {
		update(func() {
			if a.closed {
				return
			}
			f()
		})
	}
}

// post returns how a reply reaches the view: through the window when there is one, and at once in tests.
func (a *App) post() func(func()) {
	if a.Win == nil {
		return nil
	}
	return a.Win.Update
}

// invalidate asks for a frame when a window is open and the app has not closed.
func (a *App) invalidate() {
	if a.Win != nil && !a.closed {
		a.Win.Invalidate()
	}
}

// update runs f on the UI thread, or at once when there is no window.
func (a *App) update(f func()) {
	if a.closed {
		return
	}
	if a.Win == nil {
		f()
		return
	}
	a.Win.Update(f)
}
