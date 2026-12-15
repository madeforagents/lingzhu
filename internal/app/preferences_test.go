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
	_ = menu
	for _, item := range []string{"偏好设置", "外观", "模型"} {
		if !tt.HasText(item) {
			t.Errorf("no %q in %q", item, tt.Texts())
		}
	}
}

// Appearance opens its dialog, which offers the themes.
func TestAppearanceDialog(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("外观"); err != nil {
		t.Fatal(err)
	}
	if !a.view.appearanceOpen.Peek() {
		t.Fatal("the appearance dialog did not open")
	}
	for _, want := range []string{"主题", "暖白", "蓝灰", "米纸"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if err := tt.Click("关闭"); err != nil {
		t.Fatal(err)
	}
	if a.view.appearanceOpen.Peek() {
		t.Error("the appearance dialog stays open")
	}
}

// Preferences turns desktop notifications off and keeps the choice.
func TestPreferencesNotifications(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("偏好设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(a.text.PreferencesNotificationsEnabled()); err != nil {
		t.Fatal(err)
	}
	if a.notifications {
		t.Error("desktop notifications stay on")
	}
}

// Preferences explains when the system blocks notifications.
func TestPreferencesNotificationBlocked(t *testing.T) {
	a := New()
	a.notificationsBlocked = true
	a.openPreferences()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.NotificationsBlockedHint()) {
		t.Errorf("no blocked hint in %q", tt.Texts())
	}
}

// Preferences switches the interface language at once.
func TestPreferencesLanguage(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("偏好设置"); err != nil {
		t.Fatal(err)
	}
	if !a.view.preferencesOpen.Peek() {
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
