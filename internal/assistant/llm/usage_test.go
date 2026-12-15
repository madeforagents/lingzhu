package llm

import (
	"testing"
)

// Usage counts arrive under more than one provider name.
func TestTokenUsageNames(t *testing.T) {
	got := tokenUsage(&usagePayload{
		InputTokens:           7,
		OutputTokens:          4,
		ReasoningTokens:       2,
		CacheReadInputTokens:  3,
		CacheWriteInputTokens: 1,
	})
	if got.Input != 7 || got.Output != 4 || got.Reasoning != 2 || got.CacheRead != 3 || got.CacheWrite != 1 {
		t.Errorf("usage %+v", got)
	}
}

// Finish reasons are normalized, with the provider's word kept beside them.
func TestFinishReason(t *testing.T) {
	for raw, want := range map[string]string{
		"stop":           "stop",
		"length":         "length",
		"tool_calls":     "tool-calls",
		"function_call":  "tool-calls",
		"content_filter": "content-filter",
		"other":          "unknown",
	} {
		if got := finishReason(raw); got != want {
			t.Errorf("finishReason(%q) = %q, want %q", raw, got, want)
		}
	}
}
