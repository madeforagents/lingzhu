package tool

import (
	"context"
	"strings"
	"testing"
)

// The tool validates names and scopes, passes the request to the app, and only reports confirmation.
func TestRequestSecretTool(t *testing.T) {
	env := testEnv(t)
	sentinel := "sk_test_never_visible_123"
	var seen SecretRequest
	env.RequestSecret = func(_ context.Context, req SecretRequest) (SecretResult, error) {
		seen = req
		if strings.Contains(req.Name+req.Reason+req.Scope, sentinel) {
			t.Fatal("tool input carried the secret value")
		}
		return SecretResult{Name: req.Name, Scope: req.Scope, Status: SecretStatusSet}, nil
	}
	result := runTool(t, RequestSecret{}, env, requestSecretInput{Name: "API_KEY", Reason: "  needed for tests  "})
	if !strings.Contains(result.Output, "API_KEY is now set (project scope)") {
		t.Errorf("output %q", result.Output)
	}
	if seen.Name != "API_KEY" || seen.Reason != "needed for tests" || seen.Scope != "project" {
		t.Errorf("request %+v", seen)
	}

	env.RequestSecret = func(_ context.Context, req SecretRequest) (SecretResult, error) {
		return SecretResult{Name: req.Name, Scope: "global", Status: SecretStatusAlreadySet}, nil
	}
	result = runTool(t, RequestSecret{}, env, requestSecretInput{Name: "API_KEY", Scope: "global"})
	if !strings.Contains(result.Output, "API_KEY is already set (global scope)") {
		t.Errorf("already set output %q", result.Output)
	}

	env.RequestSecret = nil
	if _, err := (RequestSecret{}).Run(context.Background(), []byte(`{"name":"API_KEY"}`), env); err == nil || !strings.Contains(err.Error(), "not available") {
		t.Errorf("missing handler error %v", err)
	}
}

// Names must be uppercase POSIX identifiers and never reserved variables.
func TestRequestSecretValidation(t *testing.T) {
	env := testEnv(t)
	env.RequestSecret = func(_ context.Context, req SecretRequest) (SecretResult, error) {
		return SecretResult{Name: req.Name, Scope: req.Scope, Status: SecretStatusSet}, nil
	}
	ctx := context.Background()
	for _, input := range []string{
		`{}`,
		`{"name":"lowercase"}`,
		`{"name":"1ABC"}`,
		`{"name":"BAD-NAME"}`,
		`{"name":"` + strings.Repeat("A", 129) + `"}`,
		`{"name":"PATH"}`,
		`{"name":"LINGZHU_SESSION_ID"}`,
		`{"name":"API_KEY","scope":"machine"}`,
	} {
		if _, err := (RequestSecret{}).Run(ctx, []byte(input), env); err == nil {
			t.Errorf("accepted invalid input %s", input)
		}
	}
	if _, err := (RequestSecret{}).Run(ctx, []byte(`{"name":"API_KEY_2","scope":"global"}`), env); err != nil {
		t.Errorf("valid input rejected: %v", err)
	}
}

// request_secret is offered only when the app wired a prompt, and stays available in plan mode.
func TestRequestSecretOffered(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	if toolNames(runtime.Tools())["request_secret"] {
		t.Fatal("request_secret offered without a handler")
	}
	runtime.SetRequestSecretHandler(func(context.Context, SecretRequest) (SecretResult, error) {
		return SecretResult{}, nil
	})
	if !toolNames(runtime.Tools())["request_secret"] {
		t.Fatal("request_secret missing with a handler")
	}
	runtime.SetPlanMode(true)
	if !toolNames(runtime.Tools())["request_secret"] {
		t.Error("plan mode hid request_secret")
	}
}
