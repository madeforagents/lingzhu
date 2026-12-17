package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

const maxSecretNameLength = 128

// reservedSecretNames are environment variables a secret may never replace.
var reservedSecretNames = map[string]bool{
	"PATH":                  true,
	"HOME":                  true,
	"USER":                  true,
	"SHELL":                 true,
	"IFS":                   true,
	"LD_PRELOAD":            true,
	"LD_LIBRARY_PATH":       true,
	"DYLD_INSERT_LIBRARIES": true,
	"DYLD_LIBRARY_PATH":     true,
	"NODE_OPTIONS":          true,
	"BUN_OPTIONS":           true,
	"LINGZHU_SESSION_ID":    true,
}

// RequestSecret asks the user to provide a named environment secret in a masked prompt.
type RequestSecret struct{}

type requestSecretInput struct {
	Name   string `json:"name"`
	Reason string `json:"reason"`
	Scope  string `json:"scope"`
}

func (RequestSecret) Name() string { return "request_secret" }

func (RequestSecret) Definition() agent.ToolDef {
	return definition("request_secret",
		"Request a named environment secret (such as an API key) from the user through a masked input prompt. Use it when a command or task needs an environment variable that is not configured. The user enters the value directly into Lingzhu's local secret store; this tool only returns confirmation that it is set and injected into shell commands. Never ask the user to paste a secret in chat.",
		`{"type":"object","properties":{"name":{"type":"string","description":"Environment variable name to request (uppercase POSIX identifier, e.g. ELEVENLABS_API_KEY)"},"reason":{"type":"string","description":"Short explanation shown to the user describing why this secret is needed"},"scope":{"type":"string","enum":["project","global"],"description":"Suggested storage scope: project (default) or global"}},"required":["name"]}`)
}

func (RequestSecret) Requests(json.RawMessage, Env) ([]permission.Request, error) {
	return nil, nil
}

func (RequestSecret) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in requestSecretInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	name := strings.TrimSpace(in.Name)
	if err := validateSecretName(name); err != nil {
		return agent.ToolResult{}, err
	}
	scope := strings.ToLower(strings.TrimSpace(in.Scope))
	if scope == "" {
		scope = "project"
	}
	if scope != "project" && scope != "global" {
		return agent.ToolResult{}, fmt.Errorf("scope must be project or global")
	}
	if env.RequestSecret == nil {
		return agent.ToolResult{}, fmt.Errorf("request_secret is not available in this window")
	}
	result, err := env.RequestSecret(ctx, SecretRequest{
		Name:   name,
		Reason: strings.TrimSpace(in.Reason),
		Scope:  scope,
	})
	if err != nil {
		return agent.ToolResult{}, err
	}
	if result.Name == "" {
		result.Name = name
	}
	if result.Scope == "" {
		result.Scope = scope
	}
	switch result.Status {
	case SecretStatusAlreadySet:
		return agent.ToolResult{Output: fmt.Sprintf("%s is already set (%s scope) and available in shell commands.", result.Name, result.Scope)}, nil
	case SecretStatusSet:
		return agent.ToolResult{Output: fmt.Sprintf("%s is now set (%s scope) and available in shell commands.", result.Name, result.Scope)}, nil
	}
	return agent.ToolResult{}, fmt.Errorf("the secret request for %s did not complete", name)
}

// validateSecretName checks an uppercase POSIX environment variable name and its reserved list.
func validateSecretName(name string) error {
	if name == "" {
		return fmt.Errorf("name must not be empty")
	}
	if len(name) > maxSecretNameLength {
		return fmt.Errorf("name must be at most %d characters", maxSecretNameLength)
	}
	for i, r := range name {
		if r >= 'A' && r <= 'Z' || r == '_' || i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return fmt.Errorf("name must be an uppercase POSIX environment variable name like API_KEY")
	}
	if reservedSecretNames[name] || strings.HasPrefix(name, "LINGZHU_") {
		return fmt.Errorf("environment variable name is reserved: %s", name)
	}
	return nil
}
