package app

import (
	"runtime"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/ui/components"
	"lingzhu/internal/workspace/openapp"

	"github.com/egoist/mygo/ui"
)

// openAppErrorDelay is how long a failed launch stays in the chat header.
const openAppErrorDelay = 5 * time.Second

// openAppView is the chat header's selected application, menu and launch state.
type openAppView struct {
	current openapp.App
	menu    *ui.Signal[bool]
	busy    bool
	err     string
	token   uint64
}

// openAppOptions maps the workspace launcher to the header's localized choices.
func (a *App) openAppOptions() []components.OpenAppOption {
	apps := openapp.Apps()
	options := make([]components.OpenAppOption, 0, len(apps))
	for _, app := range apps {
		option := components.OpenAppOption{ID: string(app)}
		switch app {
		case openapp.VSCode:
			option.Label, option.Icon = a.text.OpenAppVSCode(), openAppIcons.vscode
		case openapp.Explorer:
			option.Label, option.Icon = a.openAppFileManagerLabel(), openAppIcons.explorer
		case openapp.PowerShell:
			option.Label, option.Icon = a.text.OpenAppPowerShell(), openAppIcons.powershell
		}
		options = append(options, option)
	}
	return options
}

// openAppFileManagerLabel names the platform's file manager.
func (a *App) openAppFileManagerLabel() string {
	switch runtime.GOOS {
	case "windows":
		return a.text.OpenAppExplorer()
	case "darwin":
		return a.text.OpenAppFinder()
	default:
		return a.text.OpenAppFiles()
	}
}

// openAppOption returns the choice for app, or the first when it is not offered.
func openAppOption(options []components.OpenAppOption, app openapp.App) components.OpenAppOption {
	for _, option := range options {
		if option.ID == string(app) {
			return option
		}
	}
	if len(options) == 0 {
		return components.OpenAppOption{}
	}
	return options[0]
}

// openAppProps builds the header control for a conversation's workspace.
func (a *App) openAppProps(conv *agent.Conversation) components.OpenAppProps {
	if conv == nil || conv.Workspace == "" {
		return components.OpenAppProps{}
	}
	options := a.openAppOptions()
	current := openAppOption(options, a.view.openApp.current)
	return components.OpenAppProps{
		Current:     current,
		Options:     options,
		MenuOpen:    a.view.openApp.menu,
		ActionLabel: a.text.OpenAppAction(current.Label),
		MenuLabel:   a.text.OpenAppMenu(),
		Error:       a.view.openApp.err,
		Busy:        a.view.openApp.busy,
		OnOpen: func(option components.OpenAppOption) {
			a.openWorkspaceApp(conv, openapp.App(option.ID))
		},
	}
}

// openWorkspaceApp launches the selected application without blocking the window.
func (a *App) openWorkspaceApp(conv *agent.Conversation, app openapp.App) {
	if a.view.openApp.busy || conv == nil || conv.Workspace == "" {
		return
	}
	a.view.openApp.current = app
	a.view.openApp.err = ""
	a.view.openApp.busy = true
	a.view.openApp.token++
	token := a.view.openApp.token
	workspace := conv.Workspace
	launch := a.openAppLaunch
	if launch == nil {
		launch = openapp.Open
	}
	a.touchScopes(scopeChat)
	launchAndApply := func() {
		err := launch(app, workspace)
		a.postEvent(openAppResultEvent{app: app, token: token, err: err})
	}
	if a.Win == nil {
		launchAndApply()
		return
	}
	go launchAndApply()
}

// applyOpenAppResult settles a workspace launch on the UI thread.
func (a *App) applyOpenAppResult(app openapp.App, token uint64, err error) {
	if a.closed || a.view.openApp.token != token {
		return
	}
	a.view.openApp.busy = false
	if err != nil {
		label := openAppOption(a.openAppOptions(), app).Label
		a.view.openApp.err = a.text.ErrOpenApp(label)
		time.AfterFunc(openAppErrorDelay, func() {
			a.postEvent(openAppErrorExpiredEvent{token: token})
		})
	}
}

// applyOpenAppErrorExpired clears a failed launch notice on the UI thread.
func (a *App) applyOpenAppErrorExpired(token uint64) {
	if a.closed || a.view.openApp.token != token {
		return
	}
	a.view.openApp.err = ""
}

// openAppMenu reports the selected app for tests.
func (a *App) openAppMenu() openapp.App { return a.view.openApp.current }
