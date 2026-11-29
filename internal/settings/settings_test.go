package settings

import "testing"

// The legacy custom provider keeps one key name; other providers get one
// each.
func TestKeyName(t *testing.T) {
	cases := map[string]string{
		"custom":      "api-key",
		"openai":      "provider.openai.api-key",
		"custom-a1b2": "provider.custom-a1b2.api-key",
	}
	for id, want := range cases {
		if got := KeyName(id); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}
