package app

import (
	"encoding/json"
	"errors"

	"github.com/egoist/mygo"
)

// Focus brings the window to the front, as a second launch does.
func (a *App) Focus() {
	if a.Win == nil {
		return
	}
	a.Win.Show()
	a.Win.Restore()
	a.Win.Focus()
}

// windowStateKey is the app state the window states are kept under.
const windowStateKey = "windowStates"

// errNoStore says the app has no database to keep state in.
var errNoStore = errors.New("app: no store")

// LoadWindowStates reads the window states the app saved, so the window opens where it was. A damaged state is ignored, as a damaged file was.
func (a *App) LoadWindowStates() (map[string]mygo.WindowState, error) {
	if a.store == nil {
		return nil, errNoStore
	}
	value, ok, err := a.store.LoadState(windowStateKey)
	if err != nil || !ok {
		return nil, err
	}
	var states map[string]mygo.WindowState
	if err := json.Unmarshal([]byte(value), &states); err != nil {
		return nil, nil
	}
	return states, nil
}

// SaveWindowStates keeps the window states in the app's database, so the app's data is one file.
func (a *App) SaveWindowStates(states map[string]mygo.WindowState) error {
	if a.store == nil {
		return errNoStore
	}
	data, err := json.Marshal(states)
	if err != nil {
		return err
	}
	return a.store.SaveState(windowStateKey, string(data))
}
