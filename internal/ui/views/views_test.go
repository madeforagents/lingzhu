package views

import (
	"testing"

	"lingzhu/internal/locales"
	"lingzhu/internal/ui/viewmodel"

	"github.com/egoist/mygo/ui"
)

// The appearance dialog draws its theme choices and closes through OnClose.
func TestAppearanceDialog(t *testing.T) {
	open := ui.NewSignal(true)
	theme := ui.NewSignal("")
	closed := false
	text := locales.In("en")
	tt := ui.NewTester(func() {
		AppearanceDialog(AppearanceProps{
			Open:       open,
			Text:       text,
			Theme:      theme,
			ThemeNames: []string{"", "slate", "sepia"},
			OnClose:    func() { closed = true },
		})
	}, 500, 400)
	tt.Frame()
	if !tt.HasText("Appearance") || !tt.HasText("Warm") || !tt.HasText("Slate") || !tt.HasText("Sepia") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	if open.Peek() || !closed {
		t.Errorf("open %v, closed %v", open.Peek(), closed)
	}
}

// The permission dialog names the request and reports the decision.
func TestPermissionDialog(t *testing.T) {
	text := locales.In("en")
	open := ui.NewSignal(true)
	decision := viewmodel.PermissionDecision(255)
	tt := ui.NewTester(func() {
		PermissionDialog(PermissionProps{
			Open: open,
			Prompt: func() *PermissionPrompt {
				return &PermissionPrompt{
					Action:      "shell",
					Resources:   []string{"go test ./..."},
					CanRemember: true,
				}
			},
			Text: text,
			OnDecision: func(d viewmodel.PermissionDecision) {
				decision = d
			},
		})
	}, 700, 500)
	tt.Frame()
	if !tt.HasText("go test ./...") || !tt.HasText(text.PermissionTitle()) {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click(text.PermissionOnce()); err != nil {
		t.Fatal(err)
	}
	if decision != viewmodel.AllowOnce {
		t.Errorf("decision %v", decision)
	}
}

// The question dialog draws its choices and submits.
func TestQuestionDialog(t *testing.T) {
	text := locales.In("en")
	open := ui.NewSignal(true)
	custom := ui.NewSignal("")
	submitted := false
	tt := ui.NewTester(func() {
		QuestionDialog(QuestionProps{
			Open: open,
			Prompt: func() *QuestionPrompt {
				return &QuestionPrompt{
					Question: "Pick one",
					Options:  []QuestionOption{{Label: "Fast"}, {Label: "Safe"}},
					Index:    0,
					Total:    1,
					Selected: func(int) bool { return false },
				}
			},
			Custom:    custom,
			Text:      text,
			OnToggle:  func(int) {},
			OnSubmit:  func() { submitted = true },
			OnSkip:    func() {},
			OnDismiss: func() {},
		})
	}, 700, 500)
	tt.Frame()
	if !tt.HasText("Pick one") || !tt.HasText("Fast") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click(text.QuestionSubmit()); err != nil {
		t.Fatal(err)
	}
	if !submitted {
		t.Error("the dialog did not submit")
	}
}

// The search dialog lists conversations and reports the chosen one.
func TestSearchDialog(t *testing.T) {
	text := locales.In("en")
	rev := ui.NewSignal(uint64(0))
	open := ui.NewSignal(true)
	query := ui.NewSignal("")
	index := ui.NewSignal(0)
	chosen := uint64(0)
	tt := ui.NewTester(func() {
		SearchDialog(SearchProps{
			Rev:   rev,
			Open:  open,
			Query: query,
			Index: index,
			Results: func(string) []viewmodel.SearchItem {
				return []viewmodel.SearchItem{{ID: 7, Title: "SQL index"}}
			},
			Text: text,
			OnChoose: func(id uint64) {
				chosen = id
			},
		})
	}, 1000, 700)
	tt.Frame()
	if !tt.HasText("SQL index") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("SQL index"); err != nil {
		t.Fatal(err)
	}
	if chosen != 7 {
		t.Errorf("chosen %d", chosen)
	}
}

// The settings dialog lists providers and connects through its actions.
func TestSettingsDialog(t *testing.T) {
	text := locales.In("en")
	rev := ui.NewSignal(uint64(0))
	open := ui.NewSignal(true)
	name, base, chat, models, key := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	advanced := ui.NewSignal(false)
	selected := ""
	connected := false
	tt := ui.NewTester(func() {
		SettingsDialog(SettingsProps{
			Rev:  rev,
			Open: open,
			Text: text,
			Entries: func() []ProviderEntry {
				return []ProviderEntry{
					{ID: "openai", Name: "OpenAI", Preset: viewmodel.PresetID("openai")},
					{ID: "deepseek", Name: "DeepSeek", Preset: viewmodel.PresetID("deepseek")},
				}
			},
			SelectedID:  func() string { return "openai" },
			Preset:      func() viewmodel.PresetID { return viewmodel.PresetID("openai") },
			Title:       func() string { return "OpenAI" },
			Description: func() string { return "OpenAI models" },
			KeyOptional: func() bool { return false },
			Form: SettingsForm{
				Name:       name,
				BaseURL:    base,
				ChatPath:   chat,
				ModelsPath: models,
				Key:        key,
				Advanced:   advanced,
			},
			Models:        func() []viewmodel.ProviderModel { return nil },
			Loading:       func() bool { return false },
			IsNew:         func() bool { return false },
			ConfirmDelete: func() bool { return false },
			Connected:     func() bool { return false },
			Message:       func() string { return "" },
			OnSelect:      func(id string) { selected = id },
			OnAdd:         func() {},
			OnConnect: func() {
				connected = true
			},
			OnDisconnect:  func() {},
			OnDelete:      func() {},
			OnToggleModel: func(string, bool) {},
		})
	}, 1000, 700)
	tt.Frame()
	if !tt.HasText(text.ProviderSettings()) || !tt.HasText("OpenAI") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("DeepSeek"); err != nil {
		t.Fatal(err)
	}
	if selected != "deepseek" {
		t.Errorf("selected %q", selected)
	}
	if err := tt.Click(text.Connect()); err != nil {
		t.Fatal(err)
	}
	if !connected {
		t.Error("the dialog did not connect")
	}
}

// The sidebar lists open conversations and reports its actions.
func TestSidebar(t *testing.T) {
	text := locales.In("en")
	rev := ui.NewSignal(uint64(0))
	selected := ui.NewSignal("")
	selectedID := ""
	newChat := false
	closed := uint64(0)
	tt := ui.NewTester(func() {
		Sidebar(SidebarProps{
			Rev:  rev,
			Text: text,
			Chats: func() []SidebarChat {
				return []SidebarChat{{ID: 1, Title: "First chat"}}
			},
			Selected: selected,
			Error:    func() string { return "" },
			OnSelected: func(id string) {
				selectedID = id
			},
			OnSearch: func() {},
			OnNewChat: func() {
				newChat = true
			},
			OnCloseChat: func(id uint64) { closed = id },
		})
	}, 800, 600)
	tt.Frame()
	if !tt.HasText("First chat") || !tt.HasText(text.NewChat()) {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("First chat"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if selectedID != "1" {
		t.Errorf("selected %q, want 1", selectedID)
	}
	if err := tt.Click(text.NewChat()); err != nil {
		t.Fatal(err)
	}
	if !newChat {
		t.Error("the sidebar did not start a chat")
	}
	if closed != 0 {
		t.Errorf("closed %d", closed)
	}
}

// The background chip opens its panel and reports the command to stop.
func TestBackgroundTasks(t *testing.T) {
	text := locales.In("en")
	open := ui.NewSignal(false)
	stopped := ""
	jobs := []viewmodel.BackgroundJob{
		{ID: "job-1", Command: "go test ./..."},
		{ID: "job-2", Command: "npm run dev", Stopping: true},
	}
	tt := ui.NewTester(func() {
		BackgroundTasks(BackgroundProps{
			Open: open,
			Text: text,
			Jobs: func() []viewmodel.BackgroundJob { return jobs },
			OnStop: func(id string) {
				stopped = id
			},
		})
	}, 700, 300)
	tt.Frame()
	if !tt.HasText(text.BackgroundTasks(2)) {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click(text.BackgroundTasks(2)); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !open.Peek() {
		t.Error("the panel did not open")
	}
	if !tt.HasText("go test ./...") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if !tt.HasText(text.BackgroundStopping()) {
		t.Errorf("no stopping label in %q", tt.Texts())
	}
	if err := tt.Click(text.BackgroundStop()); err != nil {
		t.Fatal(err)
	}
	if stopped != "job-1" {
		t.Errorf("stopped %q", stopped)
	}
}
