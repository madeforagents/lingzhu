package llm

import (
	"bytes"
	"encoding/json"

	"lingzhu/internal/agent"
)

// reasoningDelta reads reasoning text in the order providers send it and
// names the scalar field it came from. Structured details yield text but no
// scalar field.
func reasoningDelta(content, reasoning, text, details json.RawMessage) (string, string) {
	if value := reasoningText(content); value != "" {
		return value, "reasoning_content"
	}
	if value := reasoningText(reasoning); value != "" {
		return value, "reasoning"
	}
	if value := reasoningText(text); value != "" {
		return value, "reasoning_text"
	}
	return reasoningText(details), ""
}

// mergeReasoningDetails folds streamed detail fragments into the detail list
// a provider replays. Consecutive text or summary pieces of the same kind
// join; encrypted entries and conflicting identities stay separate.
func mergeReasoningDetails(current []json.RawMessage, raw json.RawMessage) []json.RawMessage {
	if len(raw) == 0 {
		return current
	}
	var delta []json.RawMessage
	if json.Unmarshal(raw, &delta) != nil {
		return current
	}
	for _, item := range delta {
		var next map[string]json.RawMessage
		if json.Unmarshal(item, &next) != nil {
			current = append(current, item)
			continue
		}
		if len(current) > 0 {
			var previous map[string]json.RawMessage
			if json.Unmarshal(current[len(current)-1], &previous) == nil {
				if merged, ok := mergeReasoningDetail(previous, next); ok {
					encoded, err := json.Marshal(merged)
					if err == nil {
						current[len(current)-1] = encoded
						continue
					}
				}
			}
		}
		current = append(current, item)
	}
	return current
}

// mergeReasoningDetail joins one text or summary fragment onto the previous
// detail when their identities agree.
func mergeReasoningDetail(previous, next map[string]json.RawMessage) (map[string]json.RawMessage, bool) {
	kind := detailString(previous, "type")
	if kind == "" || kind != detailString(next, "type") {
		return nil, false
	}
	for _, key := range []string{"id", "index", "format"} {
		if !detailSameOrMissing(previous, next, key) {
			return nil, false
		}
	}
	previousSignature := detailString(previous, "signature")
	nextSignature := detailString(next, "signature")
	if previousSignature != "" && nextSignature != "" && previousSignature != nextSignature {
		return nil, false
	}
	var textKey string
	switch kind {
	case "reasoning.text":
		textKey = "text"
	case "reasoning.summary", "summary":
		textKey = "summary"
	default:
		return nil, false
	}
	merged := make(map[string]json.RawMessage, len(previous)+len(next))
	for key, value := range previous {
		merged[key] = value
	}
	for key, value := range next {
		if key == textKey {
			continue
		}
		merged[key] = value
	}
	text := detailString(previous, textKey) + detailString(next, textKey)
	if encoded, err := json.Marshal(text); err == nil {
		merged[textKey] = encoded
	}
	// A later fragment may carry the signature for text that streamed
	// earlier, and an empty fragment must not erase one already seen.
	for _, key := range []string{"signature", "format"} {
		if detailString(previous, key) != "" && detailString(next, key) == "" {
			merged[key] = previous[key]
		}
	}
	return merged, true
}

// detailString reads a string field from a detail object.
func detailString(detail map[string]json.RawMessage, key string) string {
	raw, ok := detail[key]
	if !ok || len(raw) == 0 || string(bytes.TrimSpace(raw)) == "null" {
		return ""
	}
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return value
}

// detailSameOrMissing reports whether two detail objects agree on a field,
// treating an absent or null field as no conflict.
func detailSameOrMissing(previous, next map[string]json.RawMessage, key string) bool {
	left, leftOK := previous[key]
	right, rightOK := next[key]
	if !leftOK || !rightOK || isNull(left) || isNull(right) {
		return true
	}
	return bytes.Equal(bytes.TrimSpace(left), bytes.TrimSpace(right))
}

func isNull(raw json.RawMessage) bool {
	return len(raw) == 0 || string(bytes.TrimSpace(raw)) == "null"
}

// applyReasoning replays the provider-owned reasoning fields on an assistant
// message, but never hands one provider's native data to another.
func applyReasoning(target *chatMessage, source agent.Message, providerID string) {
	if source.Meta == nil || len(source.Meta.Native) == 0 {
		return
	}
	if source.Meta.Provider != "" && providerID != "" && source.Meta.Provider != providerID {
		return
	}
	var native agent.ReasoningNative
	if json.Unmarshal(source.Meta.Native, &native) != nil {
		return
	}
	text := reasoningTextOfMessage(source)
	switch native.Field {
	case "reasoning_content":
		target.ReasoningContent = text
	case "reasoning":
		target.Reasoning = text
	case "reasoning_text":
		target.ReasoningText = text
	}
	if len(native.Details) > 0 && !isNull(native.Details) && string(native.Details) != "[]" {
		target.ReasoningDetails = replayReasoningDetails(native.Details)
	}
	if native.Field == "" && hasKimiDetail(native.Details) {
		target.ReasoningContent = text
	}
	if native.Opaque != "" {
		target.ReasoningOpaque = native.Opaque
	}
}

// hasKimiDetail reports Kimi's bare summary/encrypted detail kinds, which
// need reasoning_content replayed beside them.
func hasKimiDetail(raw json.RawMessage) bool {
	var details []map[string]json.RawMessage
	if json.Unmarshal(raw, &details) != nil {
		return false
	}
	for _, detail := range details {
		switch detailString(detail, "type") {
		case "summary", "encrypted":
			return true
		}
	}
	return false
}

// reasoningTextOfMessage reads the reasoning text stored beside a reply.
func reasoningTextOfMessage(message agent.Message) string {
	for _, part := range message.Parts {
		if part.Type == agent.PartReasoning && part.Text != "" {
			return part.Text
		}
	}
	return ""
}

// replayReasoningDetails removes the stream-only index from the detail kinds
// that reject it on a request, leaving structured OpenRouter entries intact.
func replayReasoningDetails(raw json.RawMessage) json.RawMessage {
	var details []map[string]json.RawMessage
	if json.Unmarshal(raw, &details) != nil {
		return raw
	}
	changed := false
	for _, detail := range details {
		switch detailString(detail, "type") {
		case "summary", "encrypted":
			if _, ok := detail["index"]; ok {
				delete(detail, "index")
				changed = true
			}
		}
	}
	if !changed {
		return raw
	}
	encoded, err := json.Marshal(details)
	if err != nil {
		return raw
	}
	return encoded
}
