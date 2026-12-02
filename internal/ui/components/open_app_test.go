package components

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// testOpenAppIcon stands in for an application logo.
var testOpenAppIcon = ui.MustParseSVG([]byte(`<svg width="16" height="16" viewBox="0 0 16 16" xmlns="http://www.w3.org/2000/svg"><rect width="16" height="16" rx="3" fill="#0065A9"/></svg>`))

// The action opens the current app and the menu opens the chosen one.
func TestOpenAppButton(t *testing.T) {
	vscode := OpenAppOption{ID: "vscode", Label: "VS Code", Icon: testOpenAppIcon}
	explorer := OpenAppOption{ID: "explorer", Label: "File Explorer", Icon: testOpenAppIcon}
	var opened []string
	menu := false
	view := func(c *ui.Context) {
		OpenAppButton(c, OpenAppProps{
			Current:     vscode,
			Options:     []OpenAppOption{vscode, explorer},
			MenuOpen:    &menu,
			ActionLabel: "Open in VS Code",
			MenuLabel:   "Open with",
			OnOpen: func(option OpenAppOption) {
				opened = append(opened, option.ID)
			},
		})
	}
	tt := ui.NewTester(view, 320, 200)
	if err := tt.Click("Open in VS Code"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 1 || opened[0] != "vscode" {
		t.Fatalf("action opened %v", opened)
	}
	if err := tt.Click("Open with"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("File Explorer"); err != nil {
		t.Fatal(err)
	}
	if len(opened) != 2 || opened[1] != "explorer" {
		t.Fatalf("menu opened %v", opened)
	}
}
