package credentials

import "testing"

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
