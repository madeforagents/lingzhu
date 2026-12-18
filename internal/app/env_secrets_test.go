package app

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"
	envsecrets "lingzhu/internal/workspace/secrets"
	"lingzhu/internal/workspace/tool"

	"github.com/egoist/mygo/ui"
)

type fakeSecretVault struct {
	values map[string]string
}

func fakeSecretKey(scope, project, name string) string {
	return scope + "\x00" + project + "\x00" + name
}

func (v *fakeSecretVault) Load(scope, project, name string) (string, error) {
	return v.values[fakeSecretKey(scope, project, name)], nil
}

func (v *fakeSecretVault) Save(scope, project, name, value string) error {
	if v.values == nil {
		v.values = map[string]string{}
	}
	v.values[fakeSecretKey(scope, project, name)] = value
	return nil
}

func (v *fakeSecretVault) Delete(scope, project, name string) error {
	delete(v.values, fakeSecretKey(scope, project, name))
	return nil
}

// Secrets are listed by name and scope, injected by workspace, scrubbed, and retired after rotation.
func TestEnvSecretsStorePromptAndRedaction(t *testing.T) {
	a := New()
	a.secrets.SetVault(&fakeSecretVault{values: map[string]string{}})
	workspace := t.TempDir()
	project := envsecrets.ProjectKey(workspace)
	otherProject := envsecrets.ProjectKey(t.TempDir())
	if err := a.saveEnvSecret("global", "", "TOKEN", "global_secret_123"); err != nil {
		t.Fatal(err)
	}
	if err := a.saveEnvSecret("global", "", "API_KEY", "global_api_123"); err != nil {
		t.Fatal(err)
	}
	if err := a.saveEnvSecret("project", project, "API_KEY", "project_secret_123"); err != nil {
		t.Fatal(err)
	}
	if err := a.saveEnvSecret("project", otherProject, "OTHER", "other_secret_789"); err != nil {
		t.Fatal(err)
	}
	if got := a.envSecretPrompt(workspace); got != "- API_KEY (project)\n- TOKEN (global)" || strings.Contains(got, "project_secret_123") {
		t.Errorf("prompt list %q", got)
	}
	values := a.envSecretValues(workspace)
	if values["API_KEY"] != "project_secret_123" || values["TOKEN"] != "global_secret_123" || len(values) != 2 {
		t.Errorf("workspace values %+v", values)
	}
	otherValues := a.envSecretValues(otherProject)
	if otherValues["API_KEY"] != "global_api_123" || otherValues["OTHER"] != "other_secret_789" {
		t.Errorf("other workspace values %+v", otherValues)
	}
	redacted := a.redactEnvSecrets(workspace, "a project_secret_123 b global_secret_123")
	if strings.Contains(redacted, "project_secret_123") || strings.Contains(redacted, "global_secret_123") ||
		!strings.Contains(redacted, "[REDACTED:API_KEY]") || !strings.Contains(redacted, "[REDACTED:TOKEN]") {
		t.Errorf("redacted text %q", redacted)
	}
	if got := a.redactAllEnvSecrets("other_secret_789 global_api_123 project_secret_123 global_secret_123"); strings.Contains(got, "other_secret_789") ||
		strings.Contains(got, "global_api_123") || strings.Contains(got, "project_secret_123") ||
		strings.Contains(got, "global_secret_123") || !strings.Contains(got, "[REDACTED:OTHER]") {
		t.Errorf("all-workspace redaction %q", got)
	}
	if err := a.saveEnvSecret("project", project, "API_KEY", "rotated_project_456"); err != nil {
		t.Fatal(err)
	}
	redacted = a.redactEnvSecrets(workspace, "old project_secret_123 new rotated_project_456")
	if strings.Contains(redacted, "project_secret_123") || strings.Contains(redacted, "rotated_project_456") {
		t.Errorf("rotated values not redacted: %q", redacted)
	}
	if err := a.deleteEnvSecret("project", project, "API_KEY"); err != nil {
		t.Fatal(err)
	}
	if got := a.envSecretPrompt(workspace); got != "- API_KEY (global)\n- TOKEN (global)" || strings.Contains(got, "API_KEY (project)") {
		t.Errorf("prompt after delete %q", got)
	}
	if got := a.redactEnvSecrets(workspace, "rotated_project_456"); strings.Contains(got, "rotated_project_456") {
		t.Errorf("deleted value no longer redacted: %q", got)
	}
}

// request_secret goes through the runtime, stores the secret, skips existing ones and feeds shell.
func TestToolRuntimeRequestSecret(t *testing.T) {
	a := newTestApp(t)
	a.secrets.SetVault(&fakeSecretVault{values: map[string]string{}})
	conv := a.current()
	conv.Workspace = t.TempDir()
	var seen tool.SecretRequest
	a.secretAnswer = func(req tool.SecretRequest) (tool.SecretResult, error) {
		seen = req
		if err := a.saveEnvSecret("project", envsecrets.ProjectKey(conv.Workspace), req.Name, "sk_live_12345678"); err != nil {
			return tool.SecretResult{}, err
		}
		return tool.SecretResult{Name: req.Name, Scope: "project", Status: tool.SecretStatusSet}, nil
	}
	rt := a.toolRuntime(conv)
	result, err := rt.Execute(context.Background(), agent.ToolCall{
		ID: "call_secret", Name: "request_secret", Arguments: `{"name":"API_KEY","reason":"for tests"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result.Output, "API_KEY is now set (project scope)") {
		t.Errorf("output %q", result.Output)
	}
	if seen.Name != "API_KEY" || seen.Scope != "project" || seen.Reason != "for tests" {
		t.Errorf("request %+v", seen)
	}
	command := "echo $API_KEY"
	if runtime.GOOS == "windows" {
		command = "echo %API_KEY%"
	}
	shellResult, err := rt.Execute(context.Background(), agent.ToolCall{
		ID: "call_shell", Name: "shell", Arguments: fmt.Sprintf(`{"command":%q}`, command),
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(shellResult.Output, "sk_live_12345678") || !strings.Contains(shellResult.Output, "[REDACTED:API_KEY]") {
		t.Errorf("shell output %q", shellResult.Output)
	}
	called := false
	a.secretAnswer = func(tool.SecretRequest) (tool.SecretResult, error) {
		called = true
		return tool.SecretResult{}, errors.New("should not prompt")
	}
	existing, err := rt.Execute(context.Background(), agent.ToolCall{
		ID: "call_secret_again", Name: "request_secret", Arguments: `{"name":"API_KEY"}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	if called || !strings.Contains(existing.Output, "already set (project scope)") {
		t.Errorf("existing secret result %q called=%v", existing.Output, called)
	}
}

// The secret dialog saves a masked value and turns cancellation into a dismissed tool call.
func TestSecretDialogSaveAndDismiss(t *testing.T) {
	a := New()
	vault := &fakeSecretVault{values: map[string]string{}}
	a.secrets.SetVault(vault)
	workspace := t.TempDir()
	prompt := newSecretPrompt(tool.SecretRequest{Name: "API_KEY", Reason: "For the demo", Scope: "project"}, envsecrets.ProjectKey(workspace))
	prompt.convID = a.current().ID
	a.secret.Enqueue(prompt)
	a.touch()
	tt := ui.NewTester(a.View, 1000, 700)
	t.Cleanup(tt.Close)
	tt.Frame()
	if !tt.HasText(a.text.SecretTitle("API_KEY")) || !tt.HasText("For the demo") {
		t.Fatalf("dialog texts %q", tt.Texts())
	}
	if err := tt.Click(a.text.SecretSave()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if prompt.err != a.text.SecretEmptyError() || a.secret.Current() != prompt {
		t.Fatalf("empty save err %q current %v", prompt.err, a.secret.Current() != nil)
	}
	tt.Type("sk_test_12345678")
	tt.Frame()
	if tt.HasText("sk_test_12345678") {
		t.Errorf("secret value appears in accessible texts: %q", tt.Texts())
	}
	if err := tt.Click(a.text.SecretSave()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	result := <-prompt.reply
	if result.err != nil || result.result.Status != tool.SecretStatusSet || result.result.Scope != "project" {
		t.Fatalf("save result %+v err %v", result.result, result.err)
	}
	if got, _ := vault.Load("project", envsecrets.ProjectKey(workspace), "API_KEY"); got != "sk_test_12345678" {
		t.Errorf("vault value %q", got)
	}
	if a.secret.Current() != nil || a.view.secretValue.Peek() != "" {
		t.Errorf("dialog stayed open or kept value")
	}
	if got := a.redactEnvSecrets(workspace, "value sk_test_12345678"); got != "value [REDACTED:API_KEY]" {
		t.Errorf("redacted %q", got)
	}

	dismissPrompt := newSecretPrompt(tool.SecretRequest{Name: "OTHER_KEY", Scope: "global"}, envsecrets.ProjectKey(workspace))
	dismissPrompt.convID = a.current().ID
	a.secret.Enqueue(dismissPrompt)
	a.touch()
	tt.Frame()
	if err := tt.Click(a.text.SecretCancel()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	dismissed := <-dismissPrompt.reply
	if !errors.Is(dismissed.err, agent.ErrDismissed) {
		t.Errorf("dismiss err %v", dismissed.err)
	}
}

// Scope toggling only applies when the conversation has a workspace.
func TestSecretScopeToggle(t *testing.T) {
	a := New()
	prompt := newSecretPrompt(tool.SecretRequest{Name: "API_KEY", Scope: "project"}, "/work")
	a.secret.Enqueue(prompt)
	a.toggleSecretScope()
	if prompt.scope != "global" {
		t.Errorf("scope after toggle %q", prompt.scope)
	}
	a.toggleSecretScope()
	if prompt.scope != "project" {
		t.Errorf("scope after second toggle %q", prompt.scope)
	}
	a.secret.Take()
	global := newSecretPrompt(tool.SecretRequest{Name: "API_KEY", Scope: "project"}, "")
	if global.scope != "global" {
		t.Errorf("scope without project %q", global.scope)
	}
	a.secret.Enqueue(global)
	a.toggleSecretScope()
	if global.scope != "global" {
		t.Errorf("scope toggled without project: %q", global.scope)
	}
	a.secret.Take()
}

// Background command output saved through the job store is scrubbed too.
func TestJobStoreRedactsOutput(t *testing.T) {
	a := newTestAppWithStore(t)
	a.secrets.SetVault(&fakeSecretVault{values: map[string]string{}})
	if err := a.saveEnvSecret("global", "", "API_KEY", "sk_live_12345678"); err != nil {
		t.Fatal(err)
	}
	id, err := a.jobStore().SaveOutput("leaked sk_live_12345678")
	if err != nil {
		t.Fatal(err)
	}
	body, ok, err := a.store.LoadOutput(id)
	if err != nil || !ok {
		t.Fatalf("load output ok=%v err=%v", ok, err)
	}
	if strings.Contains(body, "sk_live_12345678") || !strings.Contains(body, "[REDACTED:API_KEY]") {
		t.Errorf("saved output %q", body)
	}
}
