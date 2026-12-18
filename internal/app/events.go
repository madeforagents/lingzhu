package app

import (
	"sync"
	"time"

	"lingzhu/internal/assistant/agent"
	goalcore "lingzhu/internal/assistant/goal"
	"lingzhu/internal/assistant/provider"
	subagentcore "lingzhu/internal/assistant/subagent"
	"lingzhu/internal/workspace/job"
	"lingzhu/internal/workspace/openapp"
)

// eventDelay batches background results into one UI-thread update.
const eventDelay = 16 * time.Millisecond

// appEvent is one background result applied on the UI thread, returning the views it wakes.
type appEvent interface {
	apply(*App) viewScope
}

// mergeableAppEvent folds a newer event into the pending one.
type mergeableAppEvent interface {
	merge(next appEvent) (appEvent, bool)
}

// eventQueue orders background events and coalesces adjacent mergeable ones before one UI update.
type eventQueue struct {
	mu       sync.Mutex
	pending  []appEvent
	timer    *time.Timer
	flushing bool
	stopped  bool
	delay    time.Duration
	deliver  func([]appEvent, func())
}

// newEventQueue makes a queue that hands each batch to deliver and calls done when it has settled.
func newEventQueue(delay time.Duration, deliver func([]appEvent, func())) *eventQueue {
	return &eventQueue{delay: delay, deliver: deliver}
}

// post adds an event to the next batch.
func (q *eventQueue) post(ev appEvent) {
	if ev == nil {
		return
	}
	q.mu.Lock()
	if q.stopped {
		q.mu.Unlock()
		return
	}
	if len(q.pending) > 0 {
		if mergeable, ok := q.pending[len(q.pending)-1].(mergeableAppEvent); ok {
			if merged, ok := mergeable.merge(ev); ok {
				q.pending[len(q.pending)-1] = merged
			} else {
				q.pending = append(q.pending, ev)
			}
		} else {
			q.pending = append(q.pending, ev)
		}
	} else {
		q.pending = append(q.pending, ev)
	}
	if q.timer == nil && !q.flushing {
		q.timer = time.AfterFunc(q.delay, q.flush)
	}
	q.mu.Unlock()
}

// flush hands the current batch to the UI thread.
func (q *eventQueue) flush() {
	q.mu.Lock()
	if len(q.pending) == 0 || q.flushing {
		q.timer = nil
		q.mu.Unlock()
		return
	}
	batch := q.pending
	q.pending = nil
	q.timer = nil
	q.flushing = true
	q.mu.Unlock()
	q.deliver(batch, q.done)
}

// done releases the queue for the next batch.
func (q *eventQueue) done() {
	q.mu.Lock()
	q.flushing = false
	if !q.stopped && len(q.pending) > 0 && q.timer == nil {
		q.timer = time.AfterFunc(q.delay, q.flush)
	}
	q.mu.Unlock()
}

// stop drops pending events and prevents later batches, as closing the app does.
func (q *eventQueue) stop() {
	q.mu.Lock()
	q.stopped = true
	q.pending = nil
	if q.timer != nil {
		q.timer.Stop()
		q.timer = nil
	}
	q.mu.Unlock()
}

// postEvent schedules a background event for the UI thread, applying it at once in tests without a window.
func (a *App) postEvent(ev appEvent) {
	if ev == nil || a.closed {
		return
	}
	if a.post() == nil {
		a.touchScopes(ev.apply(a))
		return
	}
	a.events.post(ev)
}

// deliverEvents applies a batch of events on the UI thread and wakes only the views they change.
func (a *App) deliverEvents(batch []appEvent, done func()) {
	run := func() {
		defer done()
		if a.closed {
			return
		}
		var scopes viewScope
		for _, ev := range batch {
			if a.closed {
				return
			}
			scopes |= ev.apply(a)
		}
		a.touchScopes(scopes)
	}
	if a.closed {
		done()
		return
	}
	if post := a.post(); post != nil {
		post(run)
		return
	}
	run()
}

// messageSavedEvent saves one streaming message snapshot.
type messageSavedEvent struct {
	convID   uint64
	position int
	message  *agent.Message
}

func (e messageSavedEvent) apply(a *App) viewScope {
	before := a.chatErr
	a.writeMessage(e.convID, e.position, e.message)
	if a.chatErr != before {
		return scopeTimeline | scopeSidebar
	}
	return scopeTimeline
}

func (e messageSavedEvent) merge(next appEvent) (appEvent, bool) {
	n, ok := next.(messageSavedEvent)
	if !ok || n.convID != e.convID || n.position != e.position {
		return nil, false
	}
	return n, true
}

// stepSavedEvent saves one model call snapshot.
type stepSavedEvent struct {
	convID uint64
	step   *agent.Step
}

func (e stepSavedEvent) apply(a *App) viewScope {
	before := a.chatErr
	a.writeStep(e.convID, e.step)
	if a.chatErr != before {
		return scopeSidebar
	}
	return 0
}

func (e stepSavedEvent) merge(next appEvent) (appEvent, bool) {
	n, ok := next.(stepSavedEvent)
	if !ok || n.convID != e.convID || n.step == nil || e.step == nil || n.step.ID != e.step.ID {
		return nil, false
	}
	return n, true
}

// backgroundDoneEvent applies a finished background command.
type backgroundDoneEvent struct {
	record job.Record
}

func (e backgroundDoneEvent) apply(a *App) viewScope {
	a.applyBackgroundDone(e.record)
	return scopeConversation | scopeSidebar
}

// subagentDoneEvent applies a finished background subagent.
type subagentDoneEvent struct {
	rec    *subagentcore.Background
	report string
	err    error
}

func (e subagentDoneEvent) apply(a *App) viewScope {
	a.applySubagentDone(e.rec, e.report, e.err)
	return scopeConversation | scopeSidebar
}

// titleGeneratedEvent applies a generated conversation title.
type titleGeneratedEvent struct {
	conv  *agent.Conversation
	title string
}

func (e titleGeneratedEvent) apply(a *App) viewScope {
	a.applyGeneratedTitle(e.conv, e.title)
	return scopeChat | scopeSidebar
}

// turnFinishedEvent finishes a reply's bookkeeping on the UI thread.
type turnFinishedEvent struct {
	conv  *agent.Conversation
	async bool
}

func (e turnFinishedEvent) apply(a *App) viewScope {
	a.applyFinishTurn(e.conv, e.async)
	return scopeConversation | scopeSidebar
}

// goalVerdictEvent applies a goal reviewer's answer.
type goalVerdictEvent struct {
	conv    *agent.Conversation
	goal    goalcore.State
	verdict goalcore.Verdict
	err     error
}

func (e goalVerdictEvent) apply(a *App) viewScope {
	a.applyGoalVerdictResult(e.conv, e.goal, e.verdict, e.err)
	return scopeConversation | scopeSidebar
}

// openAppResultEvent applies a workspace launcher's result.
type openAppResultEvent struct {
	app   openapp.App
	token uint64
	err   error
}

func (e openAppResultEvent) apply(a *App) viewScope {
	a.applyOpenAppResult(e.app, e.token, e.err)
	return scopeChat
}

// openAppErrorExpiredEvent clears a failed launcher notice.
type openAppErrorExpiredEvent struct {
	token uint64
}

func (e openAppErrorExpiredEvent) apply(a *App) viewScope {
	a.applyOpenAppErrorExpired(e.token)
	return scopeChat
}

// copyDoneEvent clears a copy control's check mark.
type copyDoneEvent struct {
	key   string
	token uint64
}

func (e copyDoneEvent) apply(a *App) viewScope {
	a.applyCopyDone(e.key, e.token)
	return scopeCopy
}

// workspacePickedEvent applies a folder chosen in the system picker.
type workspacePickedEvent struct {
	conv *agent.Conversation
	path string
	err  error
}

func (e workspacePickedEvent) apply(a *App) viewScope {
	a.applyWorkspacePicked(e.conv, e.path, e.err)
	return scopeChat | scopeSidebar
}

// catalogTickEvent runs the next periodic catalog refresh.
type catalogTickEvent struct{}

func (e catalogTickEvent) apply(a *App) viewScope {
	if a.closed {
		return 0
	}
	a.RefreshCatalog()
	a.scheduleCatalogRefresh()
	return 0
}

// catalogUpdatedEvent applies a fetched catalog.
type catalogUpdatedEvent struct {
	update catalogUpdate
}

func (e catalogUpdatedEvent) apply(a *App) viewScope {
	if a.closed {
		return 0
	}
	a.applyCatalogUpdate(e.update)
	return scopeSettings | scopeChat
}

// modelRefreshTickEvent runs the next periodic model refresh.
type modelRefreshTickEvent struct{}

func (e modelRefreshTickEvent) apply(a *App) viewScope {
	if a.closed {
		return 0
	}
	a.RefreshModels()
	a.scheduleModelRefresh()
	return 0
}

// modelsFetchedEvent applies one provider's fetched model list.
type modelsFetchedEvent struct {
	cfg    provider.Config
	key    string
	models []provider.Model
}

func (e modelsFetchedEvent) apply(a *App) viewScope {
	if a.closed {
		return 0
	}
	a.applyModels(e.cfg, e.key, e.models)
	return scopeSettings | scopeChat
}

// providerModelsEvent applies the result of a provider's model refresh.
type providerModelsEvent struct {
	cfg    provider.Config
	key    string
	models []provider.Model
	err    error
}

func (e providerModelsEvent) apply(a *App) viewScope {
	a.finishModels(e.cfg, e.key, e.models, e.err)
	return scopeSettings | scopeChat
}

// compactDoneEvent finishes an on-demand compaction.
type compactDoneEvent struct {
	conv    *agent.Conversation
	changed bool
}

func (e compactDoneEvent) apply(a *App) viewScope {
	if a.closed || a.conversation(e.conv.ID) != e.conv {
		return 0
	}
	if !e.changed {
		a.chatErr = a.text.CompactNothing()
	}
	a.saveChats()
	return scopeConversation | scopeSidebar
}

// attachmentsPickedEvent adds the files chosen in the picker.
type attachmentsPickedEvent struct {
	conv  *agent.Conversation
	paths []string
}

func (e attachmentsPickedEvent) apply(a *App) viewScope {
	a.addAttachmentPaths(e.conv, e.paths)
	return scopeChat
}

// shellExpandedEvent sends a slash command after its shell blocks expanded.
type shellExpandedEvent struct {
	conv     *agent.Conversation
	expanded string
	original string
}

func (e shellExpandedEvent) apply(a *App) viewScope {
	a.sendExpanded(e.conv, e.expanded, e.original)
	return scopeConversation | scopeSidebar
}

// exportFinishedEvent shows or clears an export's error.
type exportFinishedEvent struct {
	err error
}

func (e exportFinishedEvent) apply(a *App) viewScope {
	a.applyExportFinished(e.err)
	return scopeSidebar
}

// deleteChatConfirmedEvent deletes a conversation after the user confirmed.
type deleteChatConfirmedEvent struct {
	id uint64
}

func (e deleteChatConfirmedEvent) apply(a *App) viewScope {
	a.deleteChatForever(e.id)
	return scopeChat | scopeSidebar
}

// undoConfirmedEvent rolls a conversation back after the user confirmed.
type undoConfirmedEvent struct {
	convID    uint64
	messageID uint64
}

func (e undoConfirmedEvent) apply(a *App) viewScope {
	a.undoFrom(e.convID, e.messageID)
	return scopeConversation | scopeSidebar
}

// notificationResultEvent applies the system notification call's result.
type notificationResultEvent struct {
	err error
}

func (e notificationResultEvent) apply(a *App) viewScope {
	a.applyNotificationResult(e.err)
	return scopePreferences
}

// goalWaitExpiredEvent pauses a goal whose wait ran out.
type goalWaitExpiredEvent struct {
	convID uint64
}

func (e goalWaitExpiredEvent) apply(a *App) viewScope {
	a.applyGoalWaitExpired(e.convID)
	return scopeConversation | scopeSidebar
}

// persistFailedEvent records a failed background snapshot save.
type persistFailedEvent struct {
	err error
}

func (e persistFailedEvent) apply(a *App) viewScope {
	a.chatErr = a.text.ErrSaveChats() + e.err.Error()
	return scopeSidebar
}

// mcpChangedEvent refreshes views after an MCP server changed.
type mcpChangedEvent struct{}

func (e mcpChangedEvent) apply(a *App) viewScope { return scopeMCP }

// preferencesChangedEvent refreshes the remembered approvals in the preferences dialog.
type preferencesChangedEvent struct{}

func (e preferencesChangedEvent) apply(a *App) viewScope { return scopePreferences }

// mcpToolsSavedEvent writes a server's saved tool list on the UI thread.
type mcpToolsSavedEvent struct {
	name string
	data string
}

func (e mcpToolsSavedEvent) apply(a *App) viewScope {
	if a.closed || a.store == nil {
		return 0
	}
	_ = a.store.SaveState(mcpToolCacheKey(e.name), e.data)
	return 0
}

// draftSavedEvent writes a conversation's draft after typing paused.
type draftSavedEvent struct {
	conv       *agent.Conversation
	pending    *draftSave
	generation uint64
}

func (e draftSavedEvent) apply(a *App) viewScope {
	if a.closed || a.drafts[e.conv.ID] != e.pending || e.pending.generation != e.generation {
		return 0
	}
	delete(a.drafts, e.conv.ID)
	before := a.chatErr
	a.writeDraft(e.conv)
	if a.chatErr != before {
		return scopeSidebar
	}
	return 0
}

// timelinePlaceSavedEvent writes a conversation's reading place after scrolling paused.
type timelinePlaceSavedEvent struct {
	id         uint64
	pending    *placeSave
	generation uint64
}

func (e timelinePlaceSavedEvent) apply(a *App) viewScope {
	if a.closed || a.placeSaves[e.id] != e.pending || e.pending.generation != e.generation {
		return 0
	}
	e.pending.timer = nil
	delete(a.placeSaves, e.id)
	before := a.settingsErr
	a.writeTimelinePlaces()
	if a.settingsErr != before {
		return scopeSettings
	}
	return 0
}

// permissionEnqueuedEvent adds a permission request waiting for the user.
type permissionEnqueuedEvent struct {
	prompt *permissionPrompt
}

func (e permissionEnqueuedEvent) apply(a *App) viewScope {
	a.permission.Enqueue(e.prompt)
	a.permissionWaiting(e.prompt.convID)
	return scopePermission | scopeChat
}

// permissionRemovedEvent drops a permission request whose call was canceled.
type permissionRemovedEvent struct {
	prompt *permissionPrompt
}

func (e permissionRemovedEvent) apply(a *App) viewScope {
	a.permission.Remove(e.prompt)
	return scopePermission | scopeChat
}

// questionEnqueuedEvent adds a question request waiting for the user.
type questionEnqueuedEvent struct {
	prompt *questionPrompt
}

func (e questionEnqueuedEvent) apply(a *App) viewScope {
	a.question.Enqueue(e.prompt)
	a.questionWaiting(e.prompt.convID)
	return scopeQuestion | scopeChat
}

// questionRemovedEvent drops a question request whose reply was stopped.
type questionRemovedEvent struct {
	prompt *questionPrompt
}

func (e questionRemovedEvent) apply(a *App) viewScope {
	a.question.Remove(e.prompt)
	return scopeQuestion | scopeChat
}

// secretEnqueuedEvent adds a secret request waiting for the user.
type secretEnqueuedEvent struct {
	prompt *secretPrompt
}

func (e secretEnqueuedEvent) apply(a *App) viewScope {
	a.secret.Enqueue(e.prompt)
	a.secretWaiting(e.prompt.convID)
	return scopeSecret
}

// secretRemovedEvent drops a secret request whose call ended.
type secretRemovedEvent struct {
	prompt *secretPrompt
}

func (e secretRemovedEvent) apply(a *App) viewScope {
	a.secret.Remove(e.prompt)
	return scopeSecret
}

// revealConversationEvent brings a notification's conversation to the front.
type revealConversationEvent struct {
	id uint64
}

func (e revealConversationEvent) apply(a *App) viewScope {
	if conv := a.conversation(e.id); conv != nil {
		a.selectChat(conv)
	}
	return scopeChat | scopeSidebar
}
