package credentials

import (
	"strings"
	"testing"
)

// Every provider gets one credential name.
func TestKeyName(t *testing.T) {
	cases := map[string]string{
		"custom":      "provider.custom.api-key",
		"openai":      "provider.openai.api-key",
		"custom-a1b2": "provider.custom-a1b2.api-key",
	}
	for id, want := range cases {
		if got := KeyName(id); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}

// Environment secret credential names are stable, prefixed and distinct by scope, project and name.
func TestEnvSecretKeyName(t *testing.T) {
	a := EnvSecretKeyName("project", "C:/work", "API_KEY")
	if a != EnvSecretKeyName("project", "C:/work", "API_KEY") {
		t.Error("key name is not stable")
	}
	if !strings.HasPrefix(a, "env-secret.") || len(a) != len("env-secret.")+32 {
		t.Errorf("unexpected key name %q", a)
	}
	for _, other := range []string{
		EnvSecretKeyName("global", "", "API_KEY"),
		EnvSecretKeyName("project", "C:/other", "API_KEY"),
		EnvSecretKeyName("project", "C:/work", "OTHER_KEY"),
	} {
		if other == a {
			t.Errorf("distinct secrets share key %q", a)
		}
	}
}
