package app

import "time"

// outputText returns the full output kept under id, read once and kept for the views that show it.
func (a *App) outputText(id string) string {
	if a.store == nil || id == "" {
		return ""
	}
	if text, ok := a.outputs[id]; ok {
		return text
	}
	text, ok, err := a.store.LoadOutput(id)
	if err != nil || !ok {
		return ""
	}
	if a.outputs == nil {
		a.outputs = map[string]string{}
	}
	a.outputs[id] = text
	return text
}

// cleanToolOutput removes unreferenced full outputs kept longer than a week.
func (a *App) cleanToolOutput() {
	if a.store == nil {
		return
	}
	_ = a.store.CleanupUnusedOutputs(time.Now().Add(-7 * 24 * time.Hour))
}
