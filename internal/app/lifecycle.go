package app

// Close stops late background updates and closes the database.
func (a *App) Close() {
	a.stopModelRefresh()
	a.stopCatalogRefresh()
	a.captureTimelinePlace()
	a.flushDrafts()
	a.flushTimelinePlaces()
	if a.instr != nil {
		a.instr.Close()
	}
	a.closed = true
	a.events.stop()
	a.goals.StopAll()
	a.stopBackgroundSubagents()
	if a.mcp != nil {
		a.mcp.Close()
	}
	if a.jobs != nil {
		a.jobs.Close()
	}
	if a.persist != nil {
		a.persist.close()
	}
	if a.store != nil {
		_ = a.store.Close()
		a.store = nil
	}
}
