package app

import (
	"errors"
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/llm"
	"lingzhu/internal/assistant/provider"

	"github.com/egoist/mygo/ui"
)

// Sending without a configured model opens the model picker and keeps the draft, instead of answering locally.
func TestSendWithoutModel(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("hello")
	tt.Key(0, ui.KeyEnter)
	if !a.view.modelPicker.open.Peek() {
		t.Error("the model picker did not open")
	}
	if len(a.current().Messages) != 0 {
		t.Errorf("sent without a model: %+v", a.current().Messages)
	}
	if got := a.current().Draft; got != "hello" {
		t.Errorf("draft %q after the refused send", got)
	}
}

// The conversation model picker offers the configured models.
func TestModelPicker(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	a.replaceProvider(provider.Config{
		ID: "openai", Preset: provider.OpenAI, Name: "OpenAI",
		BaseURL: "https://api.openai.com/v1",
		Models:  []provider.Model{{ID: "a", Name: "A", Tools: true}},
	})
	tt := ui.NewTester(a.View, 1000, 700)
	a.openModelPicker(a.current())
	tt.Frame()
	if !tt.HasText("选择模型") {
		t.Fatalf("no picker in %q", tt.Texts())
	}
	if !tt.HasText("OpenAI · A") {
		t.Errorf("no model choice in %q", tt.Texts())
	}
	if tt.HasText("跟随默认（OpenAI · A）") {
		t.Errorf("follow-default choice still shows in %q", tt.Texts())
	}
	a.view.modelPicker.ref = provider.Ref{Provider: "openai", Model: "a"}
	a.chooseModel(a.view.modelPicker.ref)
	if got := a.current().ModelID; got != "a" {
		t.Errorf("conversation model %q", got)
	}
}

// The model picker filters its list as the user types and chooses the highlighted match.
func TestModelPickerSearch(t *testing.T) {
	a := New()
	a.replaceProvider(provider.Config{
		ID: "openai", Preset: provider.OpenAI, Name: "OpenAI",
		Models: []provider.Model{
			{ID: "a", Name: "Alpha", Tools: true},
			{ID: "b", Name: "Beta", Tools: true},
		},
	})
	tt := ui.NewTester(a.View, 1000, 700)
	a.openModelPicker(a.current())
	tt.Frame()
	if !tt.HasText("OpenAI · Alpha") || !tt.HasText("OpenAI · Beta") {
		t.Fatalf("no models in %q", tt.Texts())
	}
	tt.Type("zzz")
	tt.Frame()
	if !tt.HasText(a.text.NoMatchingModels()) {
		t.Fatalf("no empty result in %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.view.modelPicker.query.Peek() != "" {
		t.Errorf("query %q after Escape", a.view.modelPicker.query.Peek())
	}
	if !a.view.modelPicker.open.Peek() {
		t.Error("Escape closed the picker instead of clearing the search")
	}
	tt.Type("beta")
	tt.Frame()
	if tt.HasText("OpenAI · Alpha") {
		t.Errorf("Alpha still shows after searching beta: %q", tt.Texts())
	}
	if !tt.HasText("OpenAI · Beta") {
		t.Fatalf("no Beta after searching: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := a.current().ModelID; got != "b" {
		t.Errorf("conversation model %q", got)
	}
	if a.view.modelPicker.open.Peek() {
		t.Error("the model picker stayed open")
	}
}

// The model picker moves its highlight with the arrow keys.
func TestModelPickerArrowKeys(t *testing.T) {
	a := New()
	a.replaceProvider(provider.Config{
		ID: "openai", Preset: provider.OpenAI, Name: "OpenAI",
		Models: []provider.Model{
			{ID: "a", Name: "Alpha", Tools: true},
			{ID: "b", Name: "Beta", Tools: true},
		},
	})
	tt := ui.NewTester(a.View, 1000, 700)
	a.openModelPicker(a.current())
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := a.current().ModelID; got != "b" {
		t.Errorf("conversation model %q", got)
	}
}

// The picker keeps a saved model that its provider no longer lists.
func TestModelPickerKeepsSavedModel(t *testing.T) {
	a := New()
	a.providers = []provider.Config{{
		ID: "openai", Preset: provider.OpenAI, Name: "OpenAI",
		Models: []provider.Model{{ID: "a", Name: "A", Tools: true}},
	}}
	conv := a.current()
	conv.ModelProvider = "openai"
	conv.ModelID = "gone"
	a.openModelPicker(conv)
	if a.view.modelPicker.index.Peek() != 0 {
		t.Errorf("saved model at %d", a.view.modelPicker.index.Peek())
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("OpenAI · gone") {
		t.Errorf("saved model missing from %q", tt.Texts())
	}
}

// The palette's providers action opens the provider settings.
func TestModelPickerManageRow(t *testing.T) {
	a := New()
	a.replaceProvider(provider.Config{
		ID: "openai", Preset: provider.OpenAI, Name: "OpenAI",
		Models: []provider.Model{{ID: "a", Name: "A", Tools: true}},
	})
	tt := ui.NewTester(a.View, 1000, 700)
	a.openModelPicker(a.current())
	tt.Frame()
	if err := tt.Click(a.text.ManageProviders()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.view.modelPicker.open.Peek() {
		t.Error("the model picker stayed open")
	}
	if !a.view.settings.open.Peek() {
		t.Error("the provider settings did not open")
	}
}

// A model without effort levels offers no reasoning chip.
func TestComposerReasoningHidden(t *testing.T) {
	for _, tc := range []struct {
		name    string
		efforts []string
	}{
		{name: "plain"},
		{name: "empty list", efforts: []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp(t)
			a.providers[0].Models[0].ReasoningEfforts = tc.efforts
			tt := ui.NewTester(a.View, 1000, 700)
			tt.Frame()
			if tt.HasText(a.text.ReasoningChip(a.text.ReasoningDefault())) {
				t.Errorf("a reasoning chip on a model without effort levels: %q", tt.Texts())
			}
		})
	}
}

// A reasoning model offers its levels in the composer, and the choice is what its requests ask for.
func TestComposerReasoning(t *testing.T) {
	a := newTestApp(t)
	a.providers[0].Models[0].ReasoningEfforts = []string{"low", "high", "max"}
	conv := a.current()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	label := a.reasoningLabel(conv)
	if !tt.HasText(label) {
		t.Fatalf("no reasoning chip in %q", tt.Texts())
	}
	if err := tt.Click(label); err != nil {
		t.Fatal(err)
	}
	want := []string{a.text.ReasoningDefault(), "low", "high", "max"}
	for _, item := range want {
		if !tt.HasText(item) {
			t.Fatalf("reasoning menu %q lacks %q", tt.Texts(), item)
		}
	}
	if err := tt.Click("max"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if conv.ReasoningEffort != "max" {
		t.Errorf("reasoning effort %q", conv.ReasoningEffort)
	}
	if got := a.text.ReasoningChip("max"); !tt.HasText(got) {
		t.Errorf("no %q in %q", got, tt.Texts())
	}
	client, ok := a.modelFor(conv).(*llm.Client)
	if !ok || client.ReasoningEffort != "max" {
		t.Errorf("model effort %+v", a.modelFor(conv))
	}
}

// A model's output limit travels with the client for the request.
func TestModelCarriesOutputLimit(t *testing.T) {
	a := newTestApp(t)
	a.providers[0].Models[0].MaxOutput = 4096
	client, ok := a.modelFor(a.current()).(*llm.Client)
	if !ok || client.MaxOutput != 4096 {
		t.Errorf("model output limit %+v", a.modelFor(a.current()))
	}
}

// Switching to a model without the chosen level returns to its default.
func TestModelSwitchDropsReasoning(t *testing.T) {
	a := newTestApp(t)
	a.providers[0].Models[0].ReasoningEfforts = []string{"low", "high"}
	a.providers[0].Models = append(a.providers[0].Models, provider.Model{
		ID: "plain", Name: "Plain", Tools: true,
	})
	conv := a.current()
	conv.ModelProvider = "test"
	conv.ModelID = "test"
	conv.ReasoningEffort = "high"
	a.view.modelPicker.conv = conv.ID
	a.chooseModel(provider.Ref{Provider: "test", Model: "plain"})
	if conv.ReasoningEffort != "" {
		t.Errorf("reasoning effort %q on a model without it", conv.ReasoningEffort)
	}
}

// With no models, the picker shows the providers action instead of a dropdown with nothing to choose.
func TestModelPickerWithoutModels(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	a.openModelPicker(a.current())
	tt.Frame()
	if !tt.HasText("管理供应商…") {
		t.Fatalf("no providers action in %q", tt.Texts())
	}
	if tt.HasText("添加供应商") {
		t.Errorf("the picker still offers a dropdown in %q", tt.Texts())
	}
	if err := tt.Click("管理供应商…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.view.modelPicker.open.Peek() {
		t.Error("the model picker stayed open")
	}
	if !a.view.settings.open.Peek() {
		t.Error("the provider settings did not open")
	}
}

// A conversation can choose its own model while new chats start with the same model.
func TestConversationModel(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	for _, cfg := range []provider.Config{
		{
			ID: "openai", Preset: provider.OpenAI, Name: "OpenAI",
			BaseURL: "https://api.openai.com/v1", ChatPath: "/chat/completions",
			Models: []provider.Model{{ID: "a", Name: "A", Tools: true}},
		},
		{
			ID: "custom-1", Preset: provider.Custom, Name: "Local",
			BaseURL: "http://127.0.0.1:11434/v1",
			Models:  []provider.Model{{ID: "b", Name: "B", Tools: true}},
		},
	} {
		if err := a.store.SaveProvider(cfg); err != nil {
			t.Fatal(err)
		}
		a.replaceProvider(cfg)
	}
	conv := a.current()
	if got := a.modelRef(conv); got != (provider.Ref{Provider: "openai", Model: "a"}) {
		t.Errorf("unset conversation uses %+v", got)
	}
	a.view.modelPicker.conv = conv.ID
	a.chooseModel(provider.Ref{Provider: "custom-1", Model: "b"})
	if conv.ModelProvider != "custom-1" || conv.ModelID != "b" {
		t.Errorf("conversation model %q/%q", conv.ModelProvider, conv.ModelID)
	}
	if got := a.modelRef(conv); got != (provider.Ref{Provider: "custom-1", Model: "b"}) {
		t.Errorf("model ref %+v", got)
	}
	if a.lastModel != (provider.Ref{Provider: "custom-1", Model: "b"}) {
		t.Errorf("last model %+v", a.lastModel)
	}
	next := a.newChat()
	if got := a.modelRef(next); got != (provider.Ref{Provider: "custom-1", Model: "b"}) {
		t.Errorf("new chat uses %+v", got)
	}
}

// A conversation without its own model uses the one chosen last, and falls back to the first when that model is gone.
func TestLastModelFallback(t *testing.T) {
	a := New()
	a.providers = []provider.Config{{
		ID: "openai", Preset: provider.OpenAI, Name: "OpenAI",
		Models: []provider.Model{{ID: "a", Name: "A"}, {ID: "b", Name: "B"}},
	}}
	a.lastModel = provider.Ref{Provider: "openai", Model: "b"}
	conv := a.current()
	if got := a.modelRef(conv); got != a.lastModel {
		t.Errorf("unset conversation uses %+v", got)
	}
	a.lastModel = provider.Ref{Provider: "openai", Model: "gone"}
	if got := a.modelRef(conv); got != (provider.Ref{Provider: "openai", Model: "a"}) {
		t.Errorf("missing last model uses %+v", got)
	}
}

// The model chosen last comes back after a restart, instead of the first.
func TestLastModelPersists(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	a.providers = []provider.Config{{
		ID: "custom-1", Preset: provider.Custom, Name: "Local",
		Models: []provider.Model{{ID: "first"}, {ID: "b"}},
	}}
	a.rememberModel(provider.Ref{Provider: "custom-1", Model: "b"})
	a.Close()

	b := New()
	b.dataDir = a.dataDir
	b.providers = a.providers
	defer b.Close()
	if err := b.openStore(); err != nil {
		t.Fatal(err)
	}
	b.loadLastModel()
	if got := b.modelRef(b.current()); got != (provider.Ref{Provider: "custom-1", Model: "b"}) {
		t.Errorf("restarted model %+v", got)
	}
}

// Preset default limits defer to catalog limits, while reported provider limits win.
func TestModelLimitsPreferCatalogForDefaults(t *testing.T) {
	a := New()
	catalog, err := provider.ParseCatalog([]byte(`{"openai":{"models":{"m":{"limit":{"context":200000,"output":32000}}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	a.applyCatalog(catalog)
	model := provider.Model{
		ID: "m", Tools: true, ContextWindow: 128000, MaxOutput: 4096,
		ContextEstimated: true, OutputEstimated: true,
	}
	a.providers = []provider.Config{{ID: "openai", Preset: provider.OpenAI, Models: []provider.Model{model}}}
	conv := a.current()
	conv.ModelProvider, conv.ModelID = "openai", "m"
	contextWindow, maxOutput := a.modelLimits(conv)
	if contextWindow != 200000 || maxOutput != 32000 {
		t.Errorf("estimated limits %d/%d, want catalog limits", contextWindow, maxOutput)
	}
	model.ContextEstimated, model.OutputEstimated = false, false
	a.providers[0].Models[0] = model
	contextWindow, maxOutput = a.modelLimits(conv)
	if contextWindow != 128000 || maxOutput != 4096 {
		t.Errorf("reported limits %d/%d, want provider limits", contextWindow, maxOutput)
	}
}

// A model failure reads in the interface's language, whatever its kind.
func TestModelError(t *testing.T) {
	a := New()
	cases := []struct {
		err  error
		want string
	}{
		{&llm.Error{Kind: llm.ErrStatus, Status: "401 Unauthorized", Body: "bad key"}, a.text.ModelStatus("401 Unauthorized", "bad key")},
		{&llm.Error{Kind: llm.ErrParse, Err: errors.New("bad json")}, a.text.ModelParse("bad json")},
		{&llm.Error{Kind: llm.ErrServer, Message: "rate limit"}, a.text.ModelServer("rate limit")},
		{&llm.Error{Kind: llm.ErrRead, Err: errors.New("reset")}, a.text.ModelRead("reset")},
		{&llm.Error{Kind: llm.ErrIdle, Err: errors.New("i/o timeout")}, a.text.ModelIdle()},
		{agent.ErrContentFilter, a.text.ModelContentFilter()},
	}
	for _, c := range cases {
		if got := a.modelError(c.err); got != c.want {
			t.Errorf("%v says %q, want %q", c.err, got, c.want)
		}
	}
	if got := a.modelError(errors.New("plain")); got != "plain" {
		t.Errorf("a plain error says %q", got)
	}
}
