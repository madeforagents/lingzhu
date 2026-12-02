package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

// Settings opens a menu upward, with Appearance and Model.
func TestSettingsMenu(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	if len(menu) != 3 || menu[0] != "偏好设置" || menu[1] != "外观" || menu[2] != "模型" {
		t.Fatalf("menu %q", menu)
	}
}

// Appearance opens its dialog, which says its options are coming.
func TestAppearanceDialog(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("外观"); err != nil {
		t.Fatal(err)
	}
	if !a.view.appearanceOpen {
		t.Fatal("the appearance dialog did not open")
	}
	if !tt.HasText("外观设置暂未提供") {
		t.Errorf("no placeholder in %q", tt.Texts())
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	if a.view.appearanceOpen {
		t.Error("the appearance dialog stays open")
	}
}

// Preferences switches the interface language at once.
func TestPreferencesLanguage(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("偏好设置"); err != nil {
		t.Fatal(err)
	}
	if !a.view.preferencesOpen {
		t.Fatal("the preferences dialog did not open")
	}
	if err := tt.Click("English"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.language; got != "en" {
		t.Errorf("language %q after choosing English", got)
	}
	if !tt.HasText("New chat") {
		t.Errorf("no English interface in %q", tt.Texts())
	}
	if err := tt.Click("简体中文"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := a.language; got != "zh-Hans" {
		t.Errorf("language %q after choosing Chinese", got)
	}
	if !tt.HasText("新建对话") {
		t.Errorf("no Chinese interface in %q", tt.Texts())
	}
}
