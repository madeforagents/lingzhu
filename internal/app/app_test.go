package app

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/llm"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/storage/store"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/workspace/tool"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type fakeLister struct {
	models []provider.Model
	cfg    provider.Config
	key    string
	called chan struct{}
}

func (f *fakeLister) List(_ context.Context, cfg provider.Config, key string) ([]provider.Model, error) {
	f.cfg = cfg
	f.key = key
	close(f.called)
	return f.models, nil
}

// textsContain reports whether any text the view shows contains s.
func textsContain(texts []string, s string) bool {
	for _, text := range texts {
		if strings.Contains(text, s) {
			return true
		}
	}
	return false
}

// Enter sends the draft, and the reply, whole without a window, shows.
func TestSendMessage(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("介绍一下你自己")
	tt.Key(0, ui.KeyEnter)

	conv := a.current()
	if conv.Draft != "" {
		t.Errorf("draft %q after sending", conv.Draft)
	}
	if len(conv.Messages) != 2 {
		t.Fatalf("%d messages after sending", len(conv.Messages))
	}
	if got := conv.Messages[0].Text; got != "介绍一下你自己" {
		t.Errorf("sent %q", got)
	}
	if conv.Title == "" {
		t.Error("no title from the first message")
	}
	if !conv.Messages[1].Done {
		t.Error("the reply streams without a window")
	}
	if !textsContain(tt.Texts(), "介绍一下你自己") {
		t.Errorf("no message in %q", tt.Texts())
	}
	if !textsContain(tt.Texts(), testReply) {
		t.Errorf("no reply in %q", tt.Texts())
	}
}

// Sending without a configured model opens the model picker and keeps the draft, instead of answering locally.
func TestSendWithoutModel(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("hello")
	tt.Key(0, ui.KeyEnter)
	if !a.view.modelPicker.open {
		t.Error("the model picker did not open")
	}
	if len(a.current().Messages) != 0 {
		t.Errorf("sent without a model: %+v", a.current().Messages)
	}
	if got := a.current().Draft; got != "hello" {
		t.Errorf("draft %q after the refused send", got)
	}
}

// A new conversation empties the chat pane and adds a sidebar item.
func TestNewChat(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("第一条消息")
	tt.Key(0, ui.KeyEnter)

	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	if len(a.chats) != 2 {
		t.Fatalf("%d conversations after the click", len(a.chats))
	}
	if a.current() != a.chats[1] {
		t.Error("the new conversation is not the chosen one")
	}
	if !tt.HasText("你好，我是灵珠") {
		t.Errorf("no welcome in %q", tt.Texts())
	}
}

// A draft is not a session yet: its welcome and composer stay centered together, and the first message sends the composer to the bottom.
func TestTemporaryChatCentered(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	send, ok := tt.Find("发送")
	if !ok {
		t.Fatalf("no send button in %q", tt.Texts())
	}
	if center := send.Y + send.H/2; center > 500 {
		t.Errorf("draft composer center is %.1f, not centered", center)
	}
	tt.Type("第一条消息")
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	send, ok = tt.Find("发送")
	if !ok {
		t.Fatalf("no send button after sending in %q", tt.Texts())
	}
	if center := send.Y + send.H/2; center < 600 {
		t.Errorf("composer center after sending is %.1f, not at the bottom", center)
	}
}

// The settings menu opens the provider dialog.
func TestProviderSettings(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("模型"); err != nil {
		t.Fatal(err)
	}
	if !tt.HasText("模型与供应商") {
		t.Fatalf("no dialog in %q", tt.Texts())
	}
	for _, name := range []string{"OpenAI", "DeepSeek", "OpenCode Go", "添加供应商"} {
		if !tt.HasText(name) {
			t.Errorf("no %q in %q", name, tt.Texts())
		}
	}
	row, ok := tt.Find("DeepSeek")
	key, keyOK := tt.Find("API Key")
	if !ok || !keyOK {
		t.Fatalf("no provider row or key field in %q", tt.Texts())
	}
	if row.Y > key.Y+8 {
		t.Errorf("provider list is not top-aligned: row y %.1f, key y %.1f", row.Y, key.Y)
	}
	if tt.HasText("服务地址") {
		t.Errorf("a built-in provider shows the base URL field")
	}
	if !tt.HasText("适合快速处理各类 AI 任务的 GPT 模型") {
		t.Errorf("no OpenAI note in %q", tt.Texts())
	}
	if err := tt.Click("OpenCode Go"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.view.settings.form.preset != provider.OpenCodeGo {
		t.Errorf("selected provider %q", a.view.settings.form.preset)
	}
	if !tt.HasText("适合所有人的低成本订阅") {
		t.Errorf("no OpenCode Go note in %q", tt.Texts())
	}
	if err := tt.Click("添加供应商"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("供应商名称") || !tt.HasText("服务地址") {
		t.Errorf("no custom form in %q", tt.Texts())
	}
	if tt.HasText("Chat 路径") {
		t.Errorf("custom paths show before Advanced opens: %q", tt.Texts())
	}
	if err := tt.Click("高级"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Chat 路径") || !tt.HasText("模型列表路径") {
		t.Errorf("no custom paths in %q", tt.Texts())
	}
	if tt.HasText("手动添加模型") || tt.HasText("上下文窗口") {
		t.Errorf("manual model form still shows in %q", tt.Texts())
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
	if menu := tt.Menu(); !slices.Equal(menu, want) {
		t.Fatalf("reasoning menu %q, want %q", menu, want)
	}
	if err := tt.ChooseMenuItem("max"); err != nil {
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
	if a.view.modelPicker.open {
		t.Error("the model picker stayed open")
	}
	if !a.view.settings.open {
		t.Error("the provider settings did not open")
	}
}

// A configured provider's models are cached and offered everywhere.
func TestProviderModels(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	cfg := provider.Config{
		ID: "openai", Preset: provider.OpenAI, Name: "OpenAI",
		BaseURL: "https://api.openai.com/v1",
	}
	a.replaceProvider(cfg)
	a.finishModels(cfg, "", []provider.Model{{ID: "gpt", Name: "GPT", Tools: true}}, nil)
	cfg, _ = a.providerByID("openai")
	if len(cfg.Models) != 1 || cfg.Models[0].ID != "gpt" {
		t.Fatalf("models %+v", cfg.Models)
	}
	options := a.modelOptions()
	if len(options) != 1 || options[0].Ref != (provider.Ref{Provider: "openai", Model: "gpt"}) {
		t.Errorf("options %+v", options)
	}
}

// A connected provider shows its models and only the disconnect action.
func TestProviderDetail(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	a.replaceProvider(provider.Config{
		ID: "openai", Preset: provider.OpenAI, Name: "OpenAI",
		BaseURL: "https://api.openai.com/v1",
		Models: []provider.Model{
			{ID: "gpt-5", Name: "GPT-5"},
			{ID: "gpt-5-mini", Name: "GPT-5 mini"},
		},
	})
	a.keys["openai"] = "key"
	tt := ui.NewTester(a.View, 1000, 700)
	a.openSettings()
	tt.Frame()
	for _, want := range []string{"模型（2）", "GPT-5", "gpt-5", "GPT-5 mini", "gpt-5-mini", "断开连接"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	for _, gone := range []string{"API Key", "保存", "刷新模型", "清除密钥"} {
		if tt.HasText(gone) {
			t.Errorf("%q still shows in %q", gone, tt.Texts())
		}
	}
	sw, ok := tt.AccessByRole(ui.RoleSwitch, "GPT-5")
	if !ok || !sw.Checked {
		t.Fatalf("no enabled switch for GPT-5: %+v", sw)
	}
	tt.ClickAt(sw.Bounds.X+sw.Bounds.W/2, sw.Bounds.Y+sw.Bounds.H/2)
	tt.Frame()
	if len(a.view.settings.form.models) == 0 || !a.view.settings.form.models[0].Disabled {
		t.Errorf("model was not disabled: %+v", a.view.settings.form.models)
	}
	if sw, ok := tt.AccessByRole(ui.RoleSwitch, "GPT-5"); !ok || sw.Checked {
		t.Errorf("switch stayed on: %+v", sw)
	}
	for _, opt := range a.modelOptions() {
		if opt.Ref.Model == "gpt-5" {
			t.Errorf("disabled model is still offered: %+v", opt)
		}
	}
}

// Refreshing a provider caches the models the service returned.
func TestRefreshProvider(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	cfg := provider.Config{
		ID: "openai", Preset: provider.OpenAI, Name: "OpenAI",
		BaseURL: "https://api.openai.com/v1", ModelsPath: "/models",
	}
	a.replaceProvider(cfg)
	a.keys["openai"] = "key"
	a.selectProvider("openai")
	fake := &fakeLister{
		models: []provider.Model{{ID: "gpt", Name: "GPT", Tools: true}},
		called: make(chan struct{}),
	}
	a.lister = fake
	a.refreshProvider("openai")
	select {
	case <-fake.called:
	case <-time.After(2 * time.Second):
		t.Fatal("model list was not requested")
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if got, ok := a.providerByID("openai"); ok && len(got.Models) == 1 {
			if fake.key != "key" {
				t.Errorf("key %q", fake.key)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("models were not cached")
}

// OpenCode Go requests carry the conversation's session and endpoint.
func TestOpenCodeGoClient(t *testing.T) {
	a := New()
	a.replaceProvider(provider.Config{
		ID: "opencode-go", Preset: provider.OpenCodeGo, Name: "OpenCode Go",
		BaseURL:  "https://opencode.ai/inference/go",
		ChatPath: "/openai/v1/chat/completions",
		Models:   []provider.Model{{ID: "glm", Name: "GLM", Tools: true}},
	})
	conv := agent.NewConversation(1)
	conv.ModelProvider = "opencode-go"
	conv.ModelID = "glm"
	model := a.modelFor(conv)
	client, ok := model.(*llm.Client)
	if !ok {
		t.Fatalf("model %T", model)
	}
	if client.ChatPath != "/openai/v1/chat/completions" {
		t.Errorf("chat path %q", client.ChatPath)
	}
	if got := client.Headers["x-opencode-session"]; got != conv.SessionID {
		t.Errorf("session header %q, want %q", got, conv.SessionID)
	}
}

// A custom provider can be added and edited without a model list.
func TestCustomProvider(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	a.beginAddProvider()
	a.view.settings.form.name = "Local"
	a.view.settings.form.baseURL = "http://127.0.0.1:11434/v1"
	a.view.settings.form.modelsPath = ""
	if !a.saveProvider() {
		t.Fatalf("save: %q", a.settingsErr)
	}
	cfg, ok := a.providerByID(a.view.settings.form.id)
	if !ok {
		t.Fatal("provider was not added")
	}
	if cfg.Name != "Local" || cfg.BaseURL != "http://127.0.0.1:11434/v1" {
		t.Errorf("provider %+v", cfg)
	}
	if len(cfg.Models) != 0 {
		t.Errorf("models %+v", cfg.Models)
	}
}

// A built-in provider needs its key before it can be saved.
func TestProviderKeyRequired(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	a.selectProvider(string(provider.OpenAI))
	a.view.settings.form.key = ""
	a.view.settings.form.keySet = false
	if a.saveProvider() {
		t.Fatal("saved OpenAI without a key")
	}
	if a.settingsErr == "" {
		t.Error("no error for a missing key")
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

// A conversation sent in one run comes back in the next.
func TestChatsPersist(t *testing.T) {
	dir := t.TempDir()
	a := newTestApp(t)
	a.dataDir = dir
	defer a.Close()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("记住这条")
	tt.Key(0, ui.KeyEnter)

	b := New()
	b.dataDir = dir
	defer b.Close()
	b.loadChats()
	if len(b.chats) != 1 {
		t.Fatalf("%d conversations after loading", len(b.chats))
	}
	conv := b.current()
	if conv.Title != "记住这条" {
		t.Errorf("title %q after loading", conv.Title)
	}
	if len(conv.Messages) != 2 {
		t.Fatalf("%d messages after loading", len(conv.Messages))
	}
	if got := conv.Messages[0].Text; got != "记住这条" {
		t.Errorf("message %q after loading", got)
	}
	if conv.Streaming() {
		t.Error("a loaded reply still streams")
	}
}

// The search dialog filters conversations, Enter opens a result, and Escape closes it.
func TestSearchChats(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("第一个话题")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第二个话题")
	tt.Key(0, ui.KeyEnter)

	if err := tt.Click("历史会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.view.search.open {
		t.Fatal("the search dialog did not open")
	}
	tt.Type("第一")
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.view.search.open {
		t.Error("the search stays open after choosing a result")
	}
	if got := a.current().Title; got != "第一个话题" {
		t.Errorf("chose %q after searching", got)
	}

	if err := tt.Click("历史会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("第一")
	tt.Frame()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.view.search.open || a.view.search.query != "" {
		t.Errorf("search %v %q after Escape", a.view.search.open, a.view.search.query)
	}

	if err := tt.Click("历史会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("不存在")
	tt.Frame()
	if !tt.HasText("没有匹配的会话") {
		t.Errorf("no empty search hint in %q", tt.Texts())
	}
	if tt.HasText("条消息") {
		t.Errorf("the search shows a message count in %q", tt.Texts())
	}
}

// A press outside the search dialog closes it.
func TestSearchOutside(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("历史会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.ClickAt(20, 20)
	tt.Frame()
	if a.view.search.open {
		t.Error("the search stays open after a press outside")
	}
	if a.view.search.query != "" {
		t.Errorf("query %q after closing", a.view.search.query)
	}
}

// The arrows move the search highlight, and Enter opens it.
func TestSearchKeys(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("第一个")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第二个")
	tt.Key(0, ui.KeyEnter)
	a.chats[0].UpdatedAt = time.Now().Add(-2 * time.Hour)
	a.chats[1].UpdatedAt = time.Now().Add(-time.Hour)

	if err := tt.Click("历史会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("个")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.current() != a.chats[0] {
		t.Errorf("chose %q after Down", a.current().Title)
	}
	if err := tt.Click("历史会话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Type("个")
	tt.Frame()
	tt.Key(0, ui.KeyDown)
	tt.Frame()
	tt.Key(0, ui.KeyUp)
	tt.Frame()
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if a.current() != a.chats[1] {
		t.Errorf("chose %q after Up", a.current().Title)
	}
}

// Closing a saved conversation hides it and keeps the chosen open one.
func TestCloseChat(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("第一个")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("第二个")
	tt.Key(0, ui.KeyEnter)

	first := a.chats[0]
	if err := tt.RightClick("第一个"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("关闭对话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.chats) != 2 || !first.Closed {
		t.Fatalf("chats after closing: %+v", a.chats)
	}
	if got := a.current().Title; got != "第二个" {
		t.Errorf("chose %q after closing", got)
	}
	if err := tt.RightClick("第二个"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("关闭对话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a.current() != nil || !a.chats[1].Closed {
		t.Fatalf("after closing the last open chat: %+v", a.chats)
	}
	if !tt.HasText(a.text.NoChats()) {
		t.Errorf("no empty view in %q", tt.Texts())
	}
	a.view.search.query = "第一个"
	results := viewmodel.SearchResults(a.chats, a.view.search.query, a.text)
	if len(results) != 1 || results[0] != first {
		t.Fatalf("search results %+v", results)
	}
	a.chooseSearchResult(first)
	if first.Closed || a.current() != first {
		t.Errorf("closed chat was not reopened: %+v", first)
	}
}

// A new conversation is kept as a draft and becomes a saved session with its first message.
func TestDraftChat(t *testing.T) {
	a := newTestApp(t)
	a.dataDir = t.TempDir()
	defer a.Close()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	a.saveChats()
	stored, err := a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 1 || !stored.Conversations[0].Temporary {
		t.Fatalf("drafts %+v", stored.Conversations)
	}
	if !a.send(a.current(), "开始会话") {
		t.Fatal("send refused")
	}
	reply := a.current().Messages[1]
	if reply.Meta == nil || reply.Meta.Provider != "test" || reply.Meta.Model != "test" {
		t.Errorf("reply meta %+v", reply.Meta)
	}
	steps, err := a.store.LoadSteps(a.current().ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(steps) != 1 || steps[0].Kind != agent.StepChat || steps[0].Status != agent.StepDone ||
		steps[0].MessageID != reply.ID || steps[0].ID != reply.Meta.StepID {
		t.Errorf("steps %+v", steps)
	}
	if a.current().Temporary {
		t.Error("the sent conversation is still temporary")
	}
	stored, err = a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 1 || stored.Conversations[0].Temporary ||
		stored.Conversations[0].Title != "开始会话" {
		t.Errorf("saved conversations %+v", stored.Conversations)
	}
}

// Unsent text typed in a draft comes back after a restart, as opencode keeps a prompt it has not sent.
func TestDraftTextPersists(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("还没发送的内容")
	if got := a.current().Draft; got != "还没发送的内容" {
		t.Fatalf("draft %q", got)
	}
	a.Close()

	b := New()
	b.dataDir = a.dataDir
	defer b.Close()
	if err := b.openStore(); err != nil {
		t.Fatal(err)
	}
	b.loadChats()
	if len(b.chats) != 1 || !b.chats[0].Temporary || b.chats[0].Draft != "还没发送的内容" {
		t.Fatalf("restored chats %+v", b.chats)
	}
	if b.current() != b.chats[0] {
		t.Errorf("restored draft is not chosen")
	}
}

// Unsent text in a saved conversation comes back too, as opencode keeps every prompt it has not sent.
func TestChatDraftPersists(t *testing.T) {
	a := newTestApp(t)
	a.dataDir = t.TempDir()
	if !a.send(a.current(), "第一条") {
		t.Fatal("send refused")
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("下一条还没发")
	if got := a.current().Draft; got != "下一条还没发" {
		t.Fatalf("draft %q", got)
	}
	a.Close()

	b := New()
	b.dataDir = a.dataDir
	defer b.Close()
	if err := b.openStore(); err != nil {
		t.Fatal(err)
	}
	b.loadChats()
	if len(b.chats) != 1 || b.chats[0].Draft != "下一条还没发" || len(b.chats[0].Messages) != 2 {
		t.Fatalf("restored chats %+v", b.chats)
	}
}

// Closing a draft forgets its text, as closing a draft tab in opencode removes what it kept.
func TestCloseDraftForgetsText(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("临时内容")
	a.closeChat(a.current().ID)
	if len(a.chats) != 0 {
		t.Fatalf("chats after closing the draft: %+v", a.chats)
	}
	stored, err := a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 0 {
		t.Errorf("drafts after close: %+v", stored.Conversations)
	}
}

// Closing the last draft leaves an empty view, not another conversation.
func TestCloseLastDraft(t *testing.T) {
	a := New()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	a.closeChat(a.current().ID)
	if len(a.chats) != 0 || a.current() != nil {
		t.Fatalf("chats after closing the last draft: %+v", a.chats)
	}
	tt.Frame()
	if !tt.HasText(a.text.NoChats()) {
		t.Errorf("no empty view in %q", tt.Texts())
	}
	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(a.chats) != 1 || !a.current().Temporary {
		t.Errorf("new chat after empty view: %+v", a.chats)
	}
}

// Closing the last saved conversation keeps it in the database, and search reopens it.
func TestCloseLastSavedChat(t *testing.T) {
	a := newTestApp(t)
	a.dataDir = t.TempDir()
	defer a.Close()
	if !a.send(a.current(), "只有一个") {
		t.Fatal("send refused")
	}
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	if stored, err := a.store.LoadChats(); err != nil || len(stored.Conversations) != 1 {
		t.Fatalf("stored before close: %+v, %v", stored, err)
	}
	closed := a.current()
	a.closeChat(closed.ID)
	if a.current() != nil || len(a.chats) != 1 || !closed.Closed {
		t.Fatalf("after close: %+v", a.chats)
	}
	stored, err := a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 1 || !stored.Conversations[0].Closed {
		t.Errorf("saved conversations after close: %+v", stored.Conversations)
	}
	a.view.search.query = "只有一个"
	results := viewmodel.SearchResults(a.chats, a.view.search.query, a.text)
	if len(results) != 1 || results[0] != closed {
		t.Fatalf("search results %+v", results)
	}
	a.chooseSearchResult(closed)
	if closed.Closed || a.current() != closed {
		t.Errorf("closed chat was not reopened: %+v", closed)
	}
	stored, err = a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 1 || stored.Conversations[0].Closed {
		t.Errorf("reopened conversation was not saved: %+v", stored.Conversations)
	}
}

// Hovering a conversation shows a close button.
func TestHoverCloseChat(t *testing.T) {
	a := newTestApp(t)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("要关闭的会话")
	tt.Key(0, ui.KeyEnter)
	if err := tt.Click("新建对话"); err != nil {
		t.Fatal(err)
	}
	tt.Type("保留的会话")
	tt.Key(0, ui.KeyEnter)
	rect, ok := tt.Find("要关闭的会话")
	if !ok {
		t.Fatal("conversation not found")
	}
	tt.Move(rect.X+20, rect.Y+rect.H/2)
	tt.Frame()
	if err := tt.Click("×"); err != nil {
		t.Fatal(err)
	}
	if len(a.chats) != 2 || !a.chats[0].Closed || a.current().Title != "保留的会话" {
		t.Errorf("chats after hover close: %+v", a.chats)
	}
}

// testReply is what the model in tests streams back.
const testReply = "test reply"

// newTestApp returns an app whose configured provider is a local test server that streams testReply.
func newTestApp(t *testing.T) *App {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"`+testReply+`"}}]}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	a := New()
	a.providers = []provider.Config{{
		ID: "test", Preset: provider.Custom, Name: "Test",
		BaseURL: srv.URL, Models: []provider.Model{{ID: "test", Name: "Test", Tools: true}},
	}}
	return a
}

// Typing pauses before the draft is written, so a fast typist writes the database once instead of on every key.
func TestDraftSaveDebounced(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("a")
	tt.Type("b")
	tt.Type("c")
	if len(a.drafts) != 1 {
		t.Fatalf("%d drafts waiting", len(a.drafts))
	}
	stored, err := a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 0 {
		t.Fatalf("a draft was written before typing paused: %+v", stored.Conversations)
	}
}

// A draft is written once typing pauses.
func TestDraftSaveAfterPause(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("paused")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		stored, err := a.store.LoadChats()
		if err != nil {
			t.Fatal(err)
		}
		if len(stored.Conversations) == 1 && stored.Conversations[0].Draft == "paused" {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("the draft was never written after the pause")
}

// Closing the app writes a draft still waiting, so nothing is lost.
func TestDraftSaveOnClose(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("unsent")
	a.Close()

	s, err := store.Open(a.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	stored, err := s.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 1 || stored.Conversations[0].Draft != "unsent" {
		t.Errorf("draft after close: %+v", stored.Conversations)
	}
}

// Closing a draft drops its pending write, so it does not come back.
func TestDraftSaveCanceledOnClose(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Type("temporary")
	a.closeChat(a.current().ID)
	time.Sleep(draftDelay + 300*time.Millisecond)
	stored, err := a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 0 {
		t.Errorf("a closed draft came back: %+v", stored.Conversations)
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

// A notice draws as a quiet line in the conversation.
func TestInstructionsNoticeRow(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID:   1,
		Role: agent.RoleNotice,
		Text: a.text.InstructionsUpdated("AGENTS.md"),
		Done: true,
	}}
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText(a.text.InstructionsUpdated("AGENTS.md")) {
		t.Errorf("no notice in %q", tt.Texts())
	}
}

// Changed files inside the workspace are named relative to it.
func TestInstructionNoticePaths(t *testing.T) {
	a := New()
	workspace := t.TempDir()
	path := filepath.Join(workspace, "AGENTS.md")
	got := a.instructionNotice(workspace, agent.InstructionChange{Changed: []string{path}})
	if !strings.Contains(got, "AGENTS.md") {
		t.Errorf("notice %q", got)
	}
}

// The window states are kept in the database, so the app's data is one file.
func TestWindowStatesInStore(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	states, err := a.LoadWindowStates()
	if err != nil || len(states) != 0 {
		t.Fatalf("states before saving: %v %v", states, err)
	}
	want := map[string]mygo.WindowState{"main": {X: 10, Y: 20, Width: 1000, Height: 700}}
	if err := a.SaveWindowStates(want); err != nil {
		t.Fatal(err)
	}
	got, err := a.LoadWindowStates()
	if err != nil {
		t.Fatal(err)
	}
	if got["main"] != want["main"] {
		t.Errorf("state %+v, want %+v", got["main"], want["main"])
	}
}

// Without a database the window states are not kept, and the window opens with its options.
func TestWindowStatesWithoutStore(t *testing.T) {
	a := New()
	if _, err := a.LoadWindowStates(); err == nil {
		t.Error("a window state was read without a store")
	}
	if err := a.SaveWindowStates(map[string]mygo.WindowState{"main": {Width: 1}}); err == nil {
		t.Error("a window state was saved without a store")
	}
}

// Conversations without a workspace use the default folder, and new chats keep it.
func TestDefaultWorkspace(t *testing.T) {
	a := New()
	dir := filepath.Join(t.TempDir(), a.text.DefaultWorkspaceName())
	a.setDefaultWorkspace(dir)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		t.Fatalf("default workspace was not created: %v", err)
	}
	if got := a.current().Workspace; got != dir {
		t.Errorf("workspace %q, want %q", got, dir)
	}
	if got := a.newChat().Workspace; got != dir {
		t.Errorf("new chat workspace %q, want %q", got, dir)
	}
}

// A conversation that already chose a workspace keeps it.
func TestDefaultWorkspaceKeepsChoice(t *testing.T) {
	a := New()
	chosen := t.TempDir()
	a.current().Workspace = chosen
	other := filepath.Join(t.TempDir(), a.text.DefaultWorkspaceName())
	a.setDefaultWorkspace(other)
	if got := a.current().Workspace; got != chosen {
		t.Errorf("workspace %q, want %q", got, chosen)
	}
}

// The draft's workspace chip lists recent folders, and choosing one moves the conversation and the latest choice to it.
func TestWorkspaceMenu(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	alpha := filepath.Join(t.TempDir(), "alpha")
	beta := filepath.Join(t.TempDir(), "beta")
	conv := a.current()
	conv.Workspace = alpha
	a.rememberWorkspace(alpha)
	a.rememberWorkspace(beta)
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if err := tt.Click("选择工作区"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("alpha") || !tt.HasText("beta") || !tt.HasText("添加工作区…") {
		t.Fatalf("menu in %q", tt.Texts())
	}
	if err := tt.Click("beta"); err != nil {
		t.Fatal(err)
	}
	if conv.Workspace != beta {
		t.Errorf("workspace %q, want %q", conv.Workspace, beta)
	}
	if want := []string{beta, alpha}; !slices.Equal(a.recentWorkspaces, want) {
		t.Errorf("recent workspaces %+v, want %+v", a.recentWorkspaces, want)
	}
}

// Recent workspaces come back after the app reopens its database.
func TestRecentWorkspacesPersist(t *testing.T) {
	dir := t.TempDir()
	a := New()
	a.dataDir = dir
	alpha := filepath.Join(t.TempDir(), "alpha")
	beta := filepath.Join(t.TempDir(), "beta")
	a.rememberWorkspace(alpha)
	a.rememberWorkspace(beta)
	a.Close()

	b := New()
	b.dataDir = dir
	defer b.Close()
	if err := b.openStore(); err != nil {
		t.Fatal(err)
	}
	b.loadRecentWorkspaces()
	if want := []string{beta, alpha}; !slices.Equal(b.recentWorkspaces, want) {
		t.Errorf("reloaded %+v, want %+v", b.recentWorkspaces, want)
	}
}

// The menu includes the folders the open conversations use.
func TestSeedRecentWorkspaces(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Workspace = filepath.Join(t.TempDir(), "alpha")
	a.defaultWorkspace = filepath.Join(t.TempDir(), "fallback")
	a.seedRecentWorkspaces()
	if want := []string{conv.Workspace, a.defaultWorkspace}; !slices.Equal(a.recentWorkspaces, want) {
		t.Errorf("seeded %+v, want %+v", a.recentWorkspaces, want)
	}
	a.recentWorkspaces = []string{a.defaultWorkspace, conv.Workspace}
	a.seedRecentWorkspaces()
	if len(a.recentWorkspaces) != 2 {
		t.Errorf("seeded duplicates: %+v", a.recentWorkspaces)
	}
}

// A workspace chosen for a saved conversation is written to the database.
func TestChooseWorkspaceSavesChat(t *testing.T) {
	a := newTestApp(t)
	a.dataDir = t.TempDir()
	defer a.Close()
	if !a.send(a.current(), "hi") {
		t.Fatal("send refused")
	}
	dir := filepath.Join(t.TempDir(), "project")
	a.chooseWorkspace(a.current(), dir)
	if err := a.openStore(); err != nil {
		t.Fatal(err)
	}
	stored, err := a.store.LoadChats()
	if err != nil {
		t.Fatal(err)
	}
	if len(stored.Conversations) != 1 || stored.Conversations[0].Workspace != dir {
		t.Errorf("stored workspace %+v", stored.Conversations)
	}
	if len(a.recentWorkspaces) == 0 || a.recentWorkspaces[0] != dir {
		t.Errorf("recent workspaces %+v", a.recentWorkspaces)
	}
	if a.defaultWorkspace != dir {
		t.Errorf("default workspace %q, want %q", a.defaultWorkspace, dir)
	}
}

// The question dialog collects choices and custom text, one question at a time.
func TestQuestionDialogAnswers(t *testing.T) {
	a := New()
	a.current().Messages = []*agent.Message{{ID: 1, Role: agent.RoleUser, Text: "go", Done: true}}
	prompt := newQuestionPrompt([]tool.QuestionPrompt{
		{Question: "Pick one", Options: []tool.QuestionOption{{Label: "Fast"}, {Label: "Safe"}}},
		{Question: "Anything else?"},
	})
	a.question.Enqueue(prompt)
	a.showQuestion()
	tt := ui.NewTester(a.View, 1000, 700)
	tt.Frame()
	if !tt.HasText("Pick one") || !tt.HasText("问题 1/2") {
		t.Fatalf("no first question in %q", tt.Texts())
	}
	if err := tt.Click("Fast"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !prompt.optionSelected(0) {
		t.Fatal("option was not selected")
	}
	if err := tt.Click("下一步"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText("Anything else?") {
		t.Fatalf("no second question in %q", tt.Texts())
	}
	prompt.custom[1] = "a note"
	if err := tt.Click("提交"); err != nil {
		t.Fatal(err)
	}
	result := <-prompt.reply
	if result.err != nil {
		t.Fatal(result.err)
	}
	if len(result.answers) != 2 || len(result.answers[0]) != 1 || result.answers[0][0] != "Fast" ||
		len(result.answers[1]) != 1 || result.answers[1][0] != "a note" {
		t.Errorf("answers %+v", result.answers)
	}
	if a.question.Current() != nil || a.view.questionOpen {
		t.Error("dialog stayed open")
	}
}

// Multiple choice toggles, single choice replaces, and custom text joins the selected labels.
func TestQuestionChoices(t *testing.T) {
	questions := []tool.QuestionPrompt{{
		Question: "Pick",
		Options:  []tool.QuestionOption{{Label: "Fast"}, {Label: "Safe"}},
		Multiple: true,
	}}
	prompt := newQuestionPrompt(questions)
	prompt.toggleOption(0)
	prompt.toggleOption(1)
	prompt.toggleOption(0)
	if prompt.optionSelected(0) || !prompt.optionSelected(1) {
		t.Fatalf("multiple selection %+v", prompt.selected)
	}
	prompt.custom[0] = "Or both"
	answers := prompt.answers()
	if len(answers[0]) != 2 || answers[0][0] != "Safe" || answers[0][1] != "Or both" {
		t.Errorf("answers %+v", answers)
	}
	prompt.questions[0].Multiple = false
	prompt.toggleOption(0)
	if !prompt.optionSelected(0) || prompt.optionSelected(1) {
		t.Errorf("single selection %+v", prompt.selected)
	}
}

// The question tool reaches the app's answer hook through the runtime.
func TestToolRuntimeQuestion(t *testing.T) {
	a := New()
	conv := a.current()
	conv.Workspace = t.TempDir()
	a.questionAnswer = func(questions []tool.QuestionPrompt) ([][]string, error) {
		if len(questions) != 1 || questions[0].Question != "Continue?" {
			return nil, errQuestionDismissed
		}
		return [][]string{{"Yes"}}, nil
	}
	runtime := a.toolRuntime(conv)
	result, err := runtime.Execute(context.Background(), agent.ToolCall{
		ID:        "call_1",
		Name:      "question",
		Arguments: `{"questions":[{"question":"Continue?"}]}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, `"Continue?"="Yes"`) {
		t.Errorf("output %q", result.Output)
	}
}
