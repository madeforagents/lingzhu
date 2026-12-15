package main

import (
	"log"

	"lingzhu/internal/app"
	"lingzhu/internal/ui/components"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Window dimensions in DIPs, matching OpenCode's 1280x800 default and leaving room for the largest dialog.
const (
	windowWidth     = 1280
	windowHeight    = 800
	windowMinWidth  = 720
	windowMinHeight = 560
)

// windowSize fits the default window to a work area so small screens keep it fully visible.
func windowSize(workArea mygo.Rectangle) (width, height int) {
	width, height = windowWidth, windowHeight
	if workArea.Width > 0 {
		width = min(width, workArea.Width)
	}
	if workArea.Height > 0 {
		height = min(height, workArea.Height)
	}
	return width, height
}

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	a := app.New()
	mygo.App.OnNotificationClick(a.NotificationClicked)
	mygo.App.OnSecondInstance(func([]string, string) {
		a.Focus()
	})
	mygo.App.WhenReady(func() {
		a.Load()
		mygo.App.SetWindowStateStore(a)
		mygo.App.OnQuit(a.Close)
		width, height := windowSize(mygo.Screen.PrimaryDisplay().WorkArea)
		a.Win = mygo.NewWindow(mygo.WindowOptions{
			Title:             "Lingzhu Agent",
			Width:             width,
			Height:            height,
			MinWidth:          min(windowMinWidth, width),
			MinHeight:         min(windowMinHeight, height),
			StateKey:          "main",
			TitleBarStyle:     mygo.TitleBarHidden,
			HideWindowButtons: true,
			BackgroundColor:   components.WindowBackground,
			Content:           ui.View(a.View),
		})
		a.Win.OnFocus(a.ClearAttention)
		a.StartModelRefresh()
		a.StartCatalogRefresh()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
