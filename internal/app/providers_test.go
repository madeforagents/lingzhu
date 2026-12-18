package app

import (
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/llm"
	"lingzhu/internal/assistant/provider"

	"github.com/egoist/mygo/ui"
)

// The settings menu opens the provider dialog.
func TestProviderSettings(t *testing.T) {
	a := New()
	a.dataDir = t.TempDir()
	defer a.Close()
	tt := ui.NewTester(a.View, 1000, 700)
	if err := tt.Click("设置"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("模型"); err != nil {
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
	tt.ClickAt(ui.Point{X: sw.Bounds.X + sw.Bounds.W/2, Y: sw.Bounds.Y + sw.Bounds.H/2})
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
	a.view.settings.name.Set("Local")
	a.view.settings.baseURL.Set("http://127.0.0.1:11434/v1")
	a.view.settings.models.Set("")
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
	a.view.settings.key.Set("")
	a.view.settings.form.keySet = false
	if a.saveProvider() {
		t.Fatal("saved OpenAI without a key")
	}
	if a.settingsErr == "" {
		t.Error("no error for a missing key")
	}
}

// saveProvider validates and stores the current form, reporting whether it was saved.
func (a *App) saveProvider() bool {
	form, ok := a.saveProviderForm(a.view.settings.formValues().providerForm)
	a.view.settings.setForm(settingsForm{providerForm: form, confirmDelete: a.view.settings.form.confirmDelete})
	if ok {
		a.view.settings.form.confirmDelete = false
	}
	a.touchScopes(scopeSettings)
	return ok
}
