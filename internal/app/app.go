// Package app wires Lingzhu's conversations, providers and settings to its window.
package app

import (
	"sync"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/convqueue"
	goalcore "lingzhu/internal/assistant/goal"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/assistant/provider"
	subagentcore "lingzhu/internal/assistant/subagent"
	"lingzhu/internal/locales"
	"lingzhu/internal/storage/store"
	"lingzhu/internal/workspace/instructions"
	"lingzhu/internal/workspace/job"
	"lingzhu/internal/workspace/mcp"
	"lingzhu/internal/workspace/openapp"
	envsecrets "lingzhu/internal/workspace/secrets"
	"lingzhu/internal/workspace/tool"

	"github.com/egoist/mygo"
)

// App is the state the window shows. Its View builds the interface from it, on the main thread, whenever the window needs a frame.
type App struct {
	// Win is the window the view draws into, set once NewWindow returns. The title bar's buttons call it, and it is nil in tests.
	Win *mygo.Window

	// providerState holds the configured providers, API keys, refresh status and last model.
	providerState
	// ruleBook holds remembered tool approvals.
	ruleBook
	// preferenceState holds saved interface and behavior preferences.
	preferenceState
	// Application state: the conversations and the chosen one.
	chats    []*agent.Conversation
	selected string
	nextID   uint64
	dataDir  string
	store    *store.Store
	// instr caches each workspace's AGENTS.md files and watches them.
	instr *instructions.Cache
	// queues holds queued prompts, steers and background notices by conversation.
	queues *convqueue.Queue
	// events orders and coalesces background results for the UI thread.
	events *eventQueue
	// persist writes streamed message and step snapshots off the UI thread.
	persist *persistQueue
	// queueEditStash keeps a draft replaced when a queued prompt is edited, restored after that prompt is sent.
	queueEditStash map[uint64]string
	// background runs shell commands in the background and reports each one to its conversation.
	background backgroundJobs
	// mcp holds the configured MCP servers' connections; mcpConfigs is what the settings edit.
	mcp        *mcp.Manager
	mcpConfigs []mcp.Config
	// subagents tracks delegated runs and child conversations.
	subagents *subagentcore.Registry
	// nativeUnsupported remembers provider and model pairs that refused native compaction.
	nativeMu          sync.Mutex
	nativeUnsupported map[string]bool
	// goals holds each conversation's goal loop state and waits.
	goals goalcore.Tracker
	// promptQueues holds permission, question and secret requests waiting for the user.
	promptQueues
	// secrets stores environment secret values and metadata, caching resolved snapshots.
	secrets *envsecrets.Manager
	// drafts holds each conversation's pending draft write.
	drafts map[uint64]*draftSave
	// histories holds each conversation's sent prompts for up/down recall.
	histories map[uint64]*historyState
	// mentionIndex holds each conversation's chosen @mention suggestion.
	mentionIndex map[uint64]int
	// commandIndex holds each conversation's chosen /command suggestion.
	commandIndex map[uint64]int
	// workspaceFiles caches each workspace's file list for @mentions.
	workspaceFiles map[string][]string
	// attachments holds each conversation's pictures waiting for its next send.
	attachments map[uint64][]agent.Attachment
	// outputs caches the full tool outputs the views read, so a frame does not query the database for each.
	outputs map[string]string
	// defaultWorkspace is where conversations without a choice start.
	defaultWorkspace string
	// recentWorkspaces are the folders the workspace menu lists, newest first.
	recentWorkspaces []string
	// timelinePlaces and preference settings live in preferenceState.
	// permissionAnswer answers requests without a window, as tests do.
	permissionAnswer func(permission.Request) permission.Decision
	// questionAnswer answers the question tool without a window, as tests do.
	questionAnswer func([]tool.QuestionPrompt) ([][]string, error)
	// secretAnswer answers request_secret without a window, as tests do.
	secretAnswer func(tool.SecretRequest) (tool.SecretResult, error)
	// notify hands desktop notifications to the system, as tests replace.
	notify  func(desktopNotification)
	focused func() bool
	// attention counts the conversations whose replies finished while the window was away.
	attention map[uint64]bool
	// loaded says the conversations are read, so a notification click can open one; one that arrives earlier waits in pendingNotification.
	loaded              bool
	pendingNotification string
	text                locales.Messages
	language            string
	lister              modelLister
	// openAppLaunch starts a desktop application for a workspace; tests replace it.
	openAppLaunch func(openapp.App, string) error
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
		view:            newViewState(),
		providerState:   newProviderState(),
		preferenceState: newPreferenceState(),
		lister:          newLister(),
		openAppLaunch:   openapp.Open,
		catalogFetch:    fetchCatalog,
		drafts:          map[uint64]*draftSave{},
		queueEditStash:  map[uint64]string{},
		outputs:         map[string]string{},
		subagents:       subagentcore.NewRegistry(),
	}
	a.notify = a.showDesktopNotification
	a.secrets = envsecrets.New(credentialEnvVault{}, a.persistEnvSecrets)
	a.focused = func() bool { return a.Win == nil || a.Win.IsFocused() }
	a.queues = convqueue.NewQueue(a.send, a.wake, a.saveQueues, a.conversation, func() bool { return a.closed })
	a.events = newEventQueue(eventDelay, a.deliverEvents)
	a.persist = newPersistQueue(a.writePersistBatch, a.reportPersistError)
	a.background.manager = job.NewManager(nil, a.backgroundDone)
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
		a.loadEnvSecrets()
		a.background.manager = job.NewManager(a.jobStore(), a.backgroundDone)
		a.background.manager.Recover()
	}
	if a.instr == nil {
		a.instr = instructions.NewCache(a.dataDir)
	}
	if a.store != nil {
		a.loadProviderState()
		a.loadRecentWorkspaces()
		a.loadTimelineStyle()
		a.loadTimelinePlaces()
		a.loadThemeVariant()
		a.loadSearchProvider()
		a.loadNotificationChoice()
	}
	a.loadMCPServers()
	a.loadCatalog()
	a.cleanToolOutput()
	a.loadChats()
	a.loadGoals()
	a.loadAttachments()
	a.initDefaultWorkspace()
	a.preloadInstructions()
	a.loaded = true
	a.openPendingNotification()
}
