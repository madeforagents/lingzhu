package app

import (
	"strconv"
	"time"

	"lingzhu/internal/ui/viewmodel"
)

// Timeline styles: grouped folds a run of calls into one activity row, and separate lists reads and file changes on rows of their own.
const (
	timelineGrouped  = viewmodel.TimelineGrouped
	timelineSeparate = viewmodel.TimelineSeparate
)

// placeDelay is how long scrolling has to pause before the reading place is written.
const placeDelay = 400 * time.Millisecond

// placeSave is one conversation's waiting place write; generation marks the newest scroll.
type placeSave struct {
	generation uint64
	timer      *time.Timer
}

// loadTimelinePlaces reads where each conversation's timeline was last being read.
func (a *App) loadTimelinePlaces() {
	if a.store == nil {
		return
	}
	places, err := a.store.LoadTimelinePlaces()
	if err != nil {
		a.loadErr = a.text.ErrLoadSettings() + err.Error()
		return
	}
	for key, value := range places {
		id, err := strconv.ParseUint(key, 10, 64)
		if err != nil || value == "" {
			continue
		}
		a.timelinePlaces[id] = value
	}
}

// timelinePlace returns a conversation's saved first visible row key.
func (a *App) timelinePlace(id uint64) string {
	return a.timelinePlaces[id]
}

// rememberTimelinePlace records a conversation's first visible row key and writes it after scrolling pauses.
func (a *App) rememberTimelinePlace(id uint64, key string) {
	if key == "" || a.timelinePlaces[id] == key {
		return
	}
	if a.timelinePlaces == nil {
		a.timelinePlaces = map[uint64]string{}
	}
	a.timelinePlaces[id] = key
	if a.dataDir == "" {
		return
	}
	pending := a.placeSaves[id]
	if pending == nil {
		pending = &placeSave{}
		a.placeSaves[id] = pending
	}
	pending.generation++
	generation := pending.generation
	if pending.timer != nil {
		pending.timer.Stop()
	}
	pending.timer = time.AfterFunc(placeDelay, func() {
		a.postEvent(timelinePlaceSavedEvent{id: id, pending: pending, generation: generation})
	})
}

// flushTimelinePlaces writes every reading place still waiting to be written, as closing the window does.
func (a *App) flushTimelinePlaces() {
	for id, pending := range a.placeSaves {
		pending.generation++
		if pending.timer != nil {
			pending.timer.Stop()
		}
		delete(a.placeSaves, id)
	}
	a.writeTimelinePlaces()
}

// writeTimelinePlaces stores every conversation's reading place now.
func (a *App) writeTimelinePlaces() {
	if a.dataDir == "" || len(a.timelinePlaces) == 0 {
		return
	}
	if err := a.openStore(); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		return
	}
	places := make(map[string]string, len(a.timelinePlaces))
	for id, key := range a.timelinePlaces {
		places[strconv.FormatUint(id, 10)] = key
	}
	if err := a.store.SaveTimelinePlaces(places); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
	}
}

// loadTimelineStyle reads how the timeline shows tool calls.
func (a *App) loadTimelineStyle() {
	if a.store == nil {
		return
	}
	style, err := a.store.LoadTimelineStyle()
	if err != nil {
		a.loadErr = a.text.ErrLoadSettings() + err.Error()
		return
	}
	if style == timelineSeparate {
		a.timelineStyle = timelineSeparate
	}
}

// setTimelineStyle shows tool calls the chosen way and remembers it.
func (a *App) setTimelineStyle(style string) {
	a.timelineStyle = style
	if a.store == nil {
		return
	}
	if err := a.store.SaveTimelineStyle(style); err != nil {
		a.settingsErr = a.text.ErrSaveSettings() + err.Error()
	}
	a.touchScopes(scopeTimeline | scopePreferences)
}
