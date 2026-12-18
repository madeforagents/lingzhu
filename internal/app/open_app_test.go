package app

import (
	"testing"
	"time"

	"lingzhu/internal/workspace/openapp"

	"github.com/egoist/mygo/ui"
)

// waitOpenApp waits for the launcher to report the app it started.
func waitOpenApp(t *testing.T, launched <-chan openapp.App) openapp.App {
	t.Helper()
	select {
	case app := <-launched:
		return app
	case <-time.After(2 * time.Second):
		t.Fatal("no application launched")
		return ""
	}
}

// The header shows no open-in-app control without a workspace.
func TestOpenAppNeedsWorkspace(t *testing.T) {
	a := New()
	a.useLanguage("en")
	tt := ui.NewTester(a.View, 1000, 700)
	if _, ok := tt.AccessNamed("Open in VS Code"); ok {
		t.Fatalf("control shown without a workspace: %v", tt.Texts())
	}
}

// The header's action opens the conversation's workspace in the selected app.
func TestOpenAppActionLaunches(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Workspace = t.TempDir()
	launched := make(chan openapp.App, 1)
	a.openAppLaunch = func(app openapp.App, dir string) error {
		if dir != conv.Workspace {
			t.Errorf("opened %q, want %q", dir, conv.Workspace)
		}
		launched <- app
		return nil
	}
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("Open in VS Code"); err != nil {
		t.Fatal(err)
	}
	if app := waitOpenApp(t, launched); app != openapp.VSCode {
		t.Errorf("opened %q", app)
	}
}

// Choosing an application in the menu remembers it and opens the workspace in it.
func TestOpenAppMenuLaunches(t *testing.T) {
	a := New()
	a.useLanguage("en")
	conv := a.current()
	conv.Workspace = t.TempDir()
	launched := make(chan openapp.App, 1)
	a.openAppLaunch = func(app openapp.App, dir string) error {
		launched <- app
		return nil
	}
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("Open with"); err != nil {
		t.Fatal(err)
	}
	label := a.openAppFileManagerLabel()
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	if got := a.view.openApp.current; got != openapp.Explorer {
		t.Errorf("selected %q", got)
	}
	tt.Frame()
	if _, ok := tt.AccessByRole(ui.RoleButton, "Open in "+label); !ok {
		t.Errorf("control did not switch: %v", tt.Texts())
	}
	if app := waitOpenApp(t, launched); app != openapp.Explorer {
		t.Errorf("opened %q", app)
	}
}

// A narrow window keeps the control at the header's end beside a long title and error.
func TestOpenAppHeaderLayout(t *testing.T) {
	a := New()
	a.useLanguage("en")
	a.current().Workspace = t.TempDir()
	a.view.openApp.err = a.text.ErrOpenApp(a.text.OpenAppVSCode())
	tt := ui.NewTester(a.View, 720, 520)
	button, ok := tt.AccessByRole(ui.RoleButton, "Open in VS Code")
	if !ok {
		t.Fatalf("no control in %q", tt.Texts())
	}
	if button.Bounds.X+button.Bounds.W > 720 {
		t.Errorf("control ends at %v, past the window", button.Bounds)
	}
}

// A failed launch leaves its message in the header.
func TestOpenAppErrorLine(t *testing.T) {
	a := New()
	a.useLanguage("en")
	a.current().Workspace = t.TempDir()
	a.view.openApp.err = a.text.ErrOpenApp(a.text.OpenAppVSCode())
	tt := ui.NewTester(a.View, 1000, 700)
	if !tt.HasText("Could not open in VS Code.") {
		t.Errorf("no error in %q", tt.Texts())
	}
}
