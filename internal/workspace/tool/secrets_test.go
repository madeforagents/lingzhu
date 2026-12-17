package tool

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

func TestSecretRedactor(t *testing.T) {
	const value = "sk_test_12345678"
	redactor := NewSecretRedactor(
		map[string]string{"API_KEY": value},
		[]SecretValue{{Name: "OLD_KEY", Value: "old_value_12345"}},
	)
	for _, input := range []string{
		"token " + value,
		"base64 " + base64.StdEncoding.EncodeToString([]byte(value)),
		"old " + base64.RawURLEncoding.EncodeToString([]byte("old_value_12345")),
	} {
		got := redactor.Text(input)
		if strings.Contains(got, value) || strings.Contains(got, "old_value_12345") || !strings.Contains(got, "[REDACTED:") {
			t.Errorf("redacted %q -> %q", input, got)
		}
	}
	if got := redactor.Text("plain text"); got != "plain text" {
		t.Errorf("plain text changed: %q", got)
	}
	if got := NewSecretRedactor(map[string]string{"SHORT": "abc"}, nil).Text("abc"); got != "abc" {
		t.Errorf("short value redacted: %q", got)
	}
	var nilRedactor *SecretRedactor
	if got := nilRedactor.Text("plain"); got != "plain" {
		t.Errorf("nil redactor changed text: %q", got)
	}
}

var errLeak = errors.New("leak failure")

type leakTool struct {
	name string
	fail bool
}

func (t leakTool) Name() string { return t.name }

func (t leakTool) Definition() agent.ToolDef {
	return definition(t.name, "test tool", `{"type":"object"}`)
}

func (t leakTool) Requests(json.RawMessage, Env) ([]permission.Request, error) { return nil, nil }

func (t leakTool) Run(ctx context.Context, _ json.RawMessage, env Env) (agent.ToolResult, error) {
	secret := env.SecretEnv()["API_KEY"]
	agent.ReportToolProgress(ctx, agent.ToolProgress{Output: "progress " + secret, Diff: "+" + secret})
	if t.fail {
		return agent.ToolResult{}, fmt.Errorf("failed with %s: %w", secret, errLeak)
	}
	return agent.ToolResult{Output: "out " + secret, Diff: "diff " + secret}, nil
}

// Runtime scrubs secrets from tool output, diffs, progress and errors while keeping error identity.
func TestRuntimeRedactsSecrets(t *testing.T) {
	env := testEnv(t)
	const secret = "sk_test_12345678"
	active := map[string]string{"API_KEY": secret}
	redactor := NewSecretRedactor(active, nil)
	rt := NewRuntime(env.Workspace, env.SessionID, nil)
	rt.tools = append(rt.tools, leakTool{name: "ok"}, leakTool{name: "fail", fail: true})
	rt.SetSecretProvider(func() map[string]string { return active }, redactor.Text)
	var progressed []agent.ToolProgress
	ctx := agent.WithToolProgress(context.Background(), func(progress agent.ToolProgress) {
		progressed = append(progressed, progress)
	})
	result, err := rt.Execute(ctx, agent.ToolCall{ID: "call_ok", Name: "ok", Arguments: "{}"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.Output, secret) || !strings.Contains(result.Output, "[REDACTED:API_KEY]") {
		t.Errorf("output not redacted: %q", result.Output)
	}
	if strings.Contains(result.Diff, secret) || !strings.Contains(result.Diff, "[REDACTED:API_KEY]") {
		t.Errorf("diff not redacted: %q", result.Diff)
	}
	if len(progressed) != 1 || strings.Contains(progressed[0].Output, secret) || strings.Contains(progressed[0].Diff, secret) {
		t.Errorf("progress not redacted: %+v", progressed)
	}
	_, err = rt.Execute(ctx, agent.ToolCall{ID: "call_fail", Name: "fail", Arguments: "{}"})
	if err == nil || strings.Contains(err.Error(), secret) || !strings.Contains(err.Error(), "[REDACTED:API_KEY]") {
		t.Errorf("error not redacted: %v", err)
	}
	if !errors.Is(err, errLeak) {
		t.Errorf("redacted error lost identity: %v", err)
	}
}

// Shell commands receive configured secrets in their environment and results are scrubbed.
func TestShellInjectsAndRedactsSecrets(t *testing.T) {
	env := testEnv(t)
	const secret = "sk_test_12345678"
	active := map[string]string{"API_KEY": secret}
	rt := NewRuntime(env.Workspace, env.SessionID, nil)
	rt.SetSecretProvider(func() map[string]string { return active }, NewSecretRedactor(active, nil).Text)
	command := "echo $API_KEY"
	if runtime.GOOS == "windows" {
		command = "echo %API_KEY%"
	}
	args, err := json.Marshal(map[string]string{"command": command})
	if err != nil {
		t.Fatal(err)
	}
	result, err := rt.Execute(context.Background(), agent.ToolCall{ID: "call_shell", Name: "shell", Arguments: string(args)})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(result.Output, secret) || !strings.Contains(result.Output, "[REDACTED:API_KEY]") {
		t.Errorf("shell output %q", result.Output)
	}
}
