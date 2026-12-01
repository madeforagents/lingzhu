// Package app wires Lingzhu's conversations, providers and settings to its window.
package app

import (
	"errors"
	"strings"
	"sync"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/instructions"
	"lingzhu/internal/job"
	"lingzhu/internal/llm"
	"lingzhu/internal/locales"
	"lingzhu/internal/permission"
	"lingzhu/internal/provider"
	"lingzhu/internal/settings"
	"lingzhu/internal/store"
	"lingzhu/internal/tool"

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
	// pausedQueues holds conversations whose queued prompts wait for the user after they stopped a reply.
	pausedQueues map[uint64]bool
	// steerQueues holds the prompt to send after an interrupted reply, so "send now" resumes with it first.
	steerQueues map[uint64]string
	// jobs runs shell commands in the background and reports each one to its conversation.
	jobs *job.Manager
	// pendingNotices holds background results waiting for a busy conversation to end.
	pendingNotices map[uint64][]pendingNotice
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

// pendingNotice is a background result waiting for a busy conversation to end.
type pendingNotice struct {
	text string
	card *agent.NoticeCard
}

// New starts with one empty conversation, in the source language until Load follows the system's.
func New() *App {
	a := &App{
		view:           newViewState(),
		keys:           map[string]string{},
		lister:         newLister(),
		catalogFetch:   fetchCatalog,
		pausedQueues:   map[uint64]bool{},
		steerQueues:    map[uint64]string{},
		pendingNotices: map[uint64][]pendingNotice{},
		timelineStyle:  timelineGrouped,
	}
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
		key, err := settings.LoadKey(cfg.ID)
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

// useLanguage shows the interface in tag, source for empty, and marks the preference the language dialog shows.
func (a *App) useLanguage(tag string) {
	a.text = locales.In(tag)
	a.view.language = preferredLanguage(tag)
}

// setLanguage shows the interface in tag and remembers it for the next launches.
func (a *App) setLanguage(tag string) {
	a.useLanguage(tag)
	if a.Win != nil {
		mygo.App.SetLocale(tag)
	}
}

// preferredLanguage is the language of the two the app ships that tag reads best.
func preferredLanguage(tag string) string {
	if strings.HasPrefix(tag, "zh") || tag == "" {
		return "zh-Hans"
	}
	return "en"
}

// modelRef is the model that answers conv: its own choice, the model the user chose last, or the first model the configured providers offer.
func (a *App) modelRef(conv *agent.Conversation) provider.Ref {
	if conv != nil && conv.ModelProvider != "" && conv.ModelID != "" {
		return provider.Ref{Provider: conv.ModelProvider, Model: conv.ModelID}
	}
	if a.availableModel(a.lastModel) {
		return a.lastModel
	}
	return a.firstModelRef()
}

// modelFor returns what answers conv's next message, or nil when no model is configured.
func (a *App) modelFor(conv *agent.Conversation) agent.Model {
	ref := a.modelRef(conv)
	if ref.Provider == "" || ref.Model == "" {
		return nil
	}
	cfg, ok := a.providerByID(ref.Provider)
	if !ok {
		return nil
	}
	client := llm.New(cfg, ref.Model, a.keys[ref.Provider])
	if conv != nil {
		client.Headers = cfg.Headers(conv.SessionID)
		client.ReasoningEffort = a.reasoningEffort(conv)
	}
	return client
}

// hasModel reports whether conv has a usable model.
func (a *App) hasModel(conv *agent.Conversation) bool {
	return a.modelFor(conv) != nil
}

// modelLimits returns the context window and output limit of conv's model, or zeros when its provider does not list them.
func (a *App) modelLimits(conv *agent.Conversation) (contextWindow, maxOutput int) {
	ref := a.modelRef(conv)
	cfg, ok := a.providerByID(ref.Provider)
	if !ok {
		return 0, 0
	}
	for _, model := range cfg.Models {
		if model.ID == ref.Model {
			return model.ContextWindow, model.MaxOutput
		}
	}
	return 0, 0
}

// modelLabel names what answers conv, or says that no model is available.
func (a *App) modelLabel(conv *agent.Conversation) string {
	ref := a.modelRef(conv)
	if ref.Provider == "" || ref.Model == "" {
		return a.text.NoModelsHint()
	}
	cfg, ok := a.providerByID(ref.Provider)
	if !ok {
		return a.text.ModelUnavailable()
	}
	for _, model := range cfg.Models {
		if model.ID == ref.Model {
			if model.Name != "" {
				return model.Name
			}
			return model.ID
		}
	}
	return ref.Model
}

// modelName is the provider-qualified label of a model.
func (a *App) modelName(ref provider.Ref) string {
	if cfg, ok := a.providerByID(ref.Provider); ok {
		name := cfg.Name
		if name == "" {
			name = cfg.ID
		}
		for _, model := range cfg.Models {
			if model.ID == ref.Model {
				if model.Name != "" {
					return name + " · " + model.Name
				}
				break
			}
		}
		return name + " · " + ref.Model
	}
	return ref.Model
}

// modelError says a model request's failure in the interface's language.
func (a *App) modelError(err error) string {
	text := a.text
	var model *llm.Error
	if !errors.As(err, &model) {
		return err.Error()
	}
	switch model.Kind {
	case llm.ErrStatus:
		return text.ModelStatus(model.Status, model.Body)
	case llm.ErrParse:
		return text.ModelParse(model.Err.Error())
	case llm.ErrServer:
		return text.ModelServer(model.Message)
	case llm.ErrIdle:
		return text.ModelIdle()
	default:
		return text.ModelRead(model.Err.Error())
	}
}

// postFor returns how a conversation's replies reach the view. Nothing reaches a closed app, so a reply that lands after the window went away cannot touch the state.
func (a *App) postFor(conv *agent.Conversation) func(func()) {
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
