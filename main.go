package main

import (
	"log"

	"lingzhu/internal/app"
	"lingzhu/internal/ui/components"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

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
		a.Win = mygo.NewWindow(mygo.WindowOptions{
			Title:             "Lingzhu Agent",
			Width:             1000,
			Height:            700,
			MinWidth:          720,
			MinHeight:         520,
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
