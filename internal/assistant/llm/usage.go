package llm

import "lingzhu/internal/assistant/agent"

// usagePayload is what OpenAI-compatible providers report for token counts, in the names they use. A provider sends one or two of each pair.
type usagePayload struct {
	PromptTokens             int `json:"prompt_tokens"`
	CompletionTokens         int `json:"completion_tokens"`
	InputTokens              int `json:"input_tokens"`
	OutputTokens             int `json:"output_tokens"`
	ReasoningTokens          int `json:"reasoning_tokens"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens"`
	CacheWriteInputTokens    int `json:"cache_write_input_tokens"`
	PromptCacheHitTokens     int `json:"prompt_cache_hit_tokens"`
	PromptCacheMissTokens    int `json:"prompt_cache_miss_tokens"`
	CachedTokens             int `json:"cached_tokens"`
	PromptTokensDetails      *struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"prompt_tokens_details"`
	CompletionTokensDetails *struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"completion_tokens_details"`
	InputTokensDetails *struct {
		CachedTokens int `json:"cached_tokens"`
	} `json:"input_tokens_details"`
	OutputTokensDetails *struct {
		ReasoningTokens int `json:"reasoning_tokens"`
	} `json:"output_tokens_details"`
}

// tokenUsage maps a provider's usage object to the counts the app keeps.
func tokenUsage(raw *usagePayload) *agent.TokenUsage {
	if raw == nil {
		return nil
	}
	usage := &agent.TokenUsage{
		Input:  firstCount(raw.PromptTokens, raw.InputTokens),
		Output: firstCount(raw.CompletionTokens, raw.OutputTokens),
	}
	if usage.Input == 0 {
		usage.Input = raw.PromptCacheHitTokens + raw.PromptCacheMissTokens
	}
	usage.Reasoning = raw.ReasoningTokens
	if raw.CompletionTokensDetails != nil && raw.CompletionTokensDetails.ReasoningTokens != 0 {
		usage.Reasoning = raw.CompletionTokensDetails.ReasoningTokens
	}
	if raw.OutputTokensDetails != nil && raw.OutputTokensDetails.ReasoningTokens != 0 {
		usage.Reasoning = raw.OutputTokensDetails.ReasoningTokens
	}
	usage.CacheRead = firstCount(raw.CacheReadInputTokens, raw.PromptCacheHitTokens, raw.CachedTokens)
	if raw.PromptTokensDetails != nil && raw.PromptTokensDetails.CachedTokens != 0 {
		usage.CacheRead = raw.PromptTokensDetails.CachedTokens
	}
	if raw.InputTokensDetails != nil && raw.InputTokensDetails.CachedTokens != 0 {
		usage.CacheRead = raw.InputTokensDetails.CachedTokens
	}
	usage.CacheWrite = firstCount(raw.CacheCreationInputTokens, raw.CacheWriteInputTokens)
	return usage
}

// firstCount returns the first non-zero count.
func firstCount(counts ...int) int {
	for _, count := range counts {
		if count != 0 {
			return count
		}
	}
	return 0
}

// finishReason maps a provider's finish reason to the names the app keeps.
func finishReason(raw string) string {
	switch raw {
	case "stop":
		return "stop"
	case "length":
		return "length"
	case "tool_calls", "function_call", "tool-call", "tool-calls":
		return "tool-calls"
	case "content_filter", "content-filter":
		return "content-filter"
	case "error":
		return "error"
	default:
		return "unknown"
	}
}
