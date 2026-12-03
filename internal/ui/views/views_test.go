package views

import (
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/locales"
	"lingzhu/internal/workspace/job"

	"github.com/egoist/mygo/ui"
)

// The appearance dialog draws its text and closes through OnClose.
func TestAppearanceDialog(t *testing.T) {
	open := true
	closed := false
	tt := ui.NewTester(func(c *ui.Context) {
		AppearanceDialog(c, AppearanceProps{
			Open:        &open,
			Title:       "Appearance",
			Placeholder: "Coming soon",
			CloseLabel:  "Close",
			OnClose:     func() { closed = true },
		})
	}, 500, 400)
	tt.Frame()
	if !tt.HasText("Appearance") || !tt.HasText("Coming soon") {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click("Close"); err != nil {
		t.Fatal(err)
	}
	if open || !closed {
		t.Errorf("open %v, closed %v", open, closed)
	}
}

// The permission dialog names the request and reports the decision.
func TestPermissionDialog(t *testing.T) {
	text := locales.In("en")
	open := true
	decision := permission.Decision(-1)
	tt := ui.NewTester(func(c *ui.Context) {
		PermissionDialog(c, PermissionProps{
			Open: &open,
			Prompt: &PermissionPrompt{
				Action:      "shell",
				Resources:   []string{"go test ./..."},
				CanRemember: true,
			},
			Text: text,
			OnDecision: func(d permission.Decision) {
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
	if decision != permission.AllowOnce {
		t.Errorf("decision %v", decision)
	}
}

// The question dialog draws its choices and submits.
func TestQuestionDialog(t *testing.T) {
	text := locales.In("en")
	open := true
	custom := ""
	submitted := false
	tt := ui.NewTester(func(c *ui.Context) {
		QuestionDialog(c, QuestionProps{
			Open: &open,
			Prompt: &QuestionPrompt{
				Question: "Pick one",
				Options:  []QuestionOption{{Label: "Fast"}, {Label: "Safe"}},
				Index:    0,
				Total:    1,
				Selected: func(int) bool { return false },
				Custom:   &custom,
			},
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
	open := true
	query, seen := "", ""
	index, moved := 0, false
	list := ui.ListState{}
	chosen := uint64(0)
	conv := &agent.Conversation{ID: 7, Title: "SQL index"}
	tt := ui.NewTester(func(c *ui.Context) {
		SearchDialog(c, SearchProps{
			Open:  &open,
			Query: &query,
			Seen:  &seen,
			Index: &index,
			Moved: &moved,
			List:  &list,
			Chats: []*agent.Conversation{conv},
			Text:  text,
			OnChoose: func(c *agent.Conversation) {
				chosen = c.ID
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
	open := true
	name, base, chat, models, key := "", "", "", "", ""
	advanced := false
	selected := ""
	connected := false
	tt := ui.NewTester(func(c *ui.Context) {
		SettingsDialog(c, SettingsProps{
			Open: &open,
			Text: text,
			Entries: []ProviderEntry{
				{ID: "openai", Name: "OpenAI", Preset: provider.OpenAI},
				{ID: "deepseek", Name: "DeepSeek", Preset: provider.DeepSeek},
			},
			SelectedID:  "openai",
			Preset:      provider.OpenAI,
			Title:       "OpenAI",
			Description: "OpenAI models",
			Form: SettingsForm{
				Name:       &name,
				BaseURL:    &base,
				ChatPath:   &chat,
				ModelsPath: &models,
				Key:        &key,
				Advanced:   &advanced,
			},
			OnSelect: func(id string) { selected = id },
			OnAdd:    func() {},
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
	selected := ""
	selectedID := ""
	newChat := false
	closed := uint64(0)
	conv := &agent.Conversation{ID: 1}
	tt := ui.NewTester(func(c *ui.Context) {
		Sidebar(c, SidebarProps{
			Text:     text,
			Chats:    []*agent.Conversation{conv},
			Selected: &selected,
			Title:    func(*agent.Conversation) string { return "First chat" },
			OnSearch: func() {},
			OnSelected: func(id string) {
				selectedID = id
			},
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
	if selected != "" {
		t.Errorf("sidebar mutated the bound selection to %q", selected)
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
	open := false
	stopped := ""
	tt := ui.NewTester(func(c *ui.Context) {
		BackgroundTasks(c, BackgroundProps{
			Open: &open,
			Text: text,
			Jobs: []job.Record{
				{ID: "job-1", Command: "go test ./..."},
				{ID: "job-2", Command: "npm run dev", Stopping: true},
			},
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
	if !open {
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

// The offer measures the last row's box: a nudge stays hidden, a screen away shows.
func TestChatScrollDistance(t *testing.T) {
	scroll := ChatScroll{
		viewport:     ui.Rect{X: 240, Y: 88, W: 760, H: 505},
		viewportConv: 7,
		lastRow:      ui.Rect{Y: 450, H: 120},
		lastRowConv:  7,
	}
	if scroll.farFromEnd(7, 30, &ui.ListState{}) {
		t.Error("a row at the end counts as far")
	}
	scroll.lastRow.Y += 600
	if !scroll.farFromEnd(7, 30, &ui.ListState{}) {
		t.Error("more than the list's height below the end is not far")
	}
	if scroll.farFromEnd(8, 30, &ui.ListState{}) {
		t.Error("another conversation's measurements count")
	}
}

// The threshold keeps a margin on the side the offer is on, so the last pixels of a scroll cannot flicker it.
func TestChatScrollHysteresis(t *testing.T) {
	hidden := ChatScroll{viewport: ui.Rect{H: 505}}
	if hidden.beyond(520) {
		t.Error("the offer shows within the margin")
	}
	if !hidden.beyond(530) {
		t.Error("the offer does not show beyond the margin")
	}
	shown := ChatScroll{viewport: ui.Rect{H: 505}, shown: true}
	if !shown.beyond(490) {
		t.Error("the offer hides within the margin")
	}
	if shown.beyond(480) {
		t.Error("the offer stays beyond the margin")
	}
}

// An offer shown while the list could measure the end stays until it can do so again, even after the last row leaves the built rows. One shown by the row count hides by it again.
func TestChatScrollKeepsMeasuredOffer(t *testing.T) {
	scroll := ChatScroll{
		viewport:     ui.Rect{Y: 88, H: 505},
		viewportConv: 7,
		shown:        true,
		shownEnd:     true,
	}
	if !scroll.farFromEnd(7, 30, &ui.ListState{}) {
		t.Error("the offer hid while the end was out of the built rows")
	}
	scroll.shownEnd = false
	if scroll.farFromEnd(7, 30, &ui.ListState{}) {
		t.Error("the offer stayed without a measured end")
	}
}
