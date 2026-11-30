package main

import (
	"log"

	"lingzhu/internal/app"
	"lingzhu/internal/components"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func main() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}
	a := app.New()
	mygo.App.OnSecondInstance(func([]string, string) {
		a.Focus()
	})
	mygo.App.WhenReady(func() {
		a.Load()
		mygo.App.OnQuit(a.Close)
		a.Win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Lingzhu Agent",
			Width:     1000,
			Height:    700,
			MinWidth:  720,
			MinHeight: 520,
			// Opens where the user left it last time.
			StateKey: "main",
			// The view draws its own title bar and window buttons, under
			// the system's resize edges.
			TitleBarStyle:     mygo.TitleBarHidden,
			HideWindowButtons: true,
			// Matches the light and dark themes, so no white flash before
			// the first frame.
			BackgroundColor: components.WindowBackground,
			// The window shows the interface MyGo draws, not a web page.
			Content: ui.View(a.View),
		})
		a.StartModelRefresh()
		a.StartCatalogRefresh()
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
