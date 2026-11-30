package provider

import (
	"encoding/json"
	"strings"
)

// modelReasoningEfforts reads the effort levels a model accepts, from the
// catalog's reasoning object and the level lists some gateways return.
func modelReasoningEfforts(m wireModel) []string {
	if levels := declaredReasoningEfforts(m); len(levels) > 0 {
		return levels
	}
	return reasoningEfforts(reasoningRaw(m))
}

// reasoningRaw returns the model's reasoning metadata, from the catalog's
// capabilities when it has them and from the flat field otherwise.
func reasoningRaw(m wireModel) json.RawMessage {
	if m.Capabilities != nil {
		if raw := m.Capabilities.Reasoning; len(raw) > 0 && string(raw) != "null" {
			return raw
		}
	}
	return m.Reasoning
}

// reasoningEfforts reads an effort list from a reasoning object or a bare
// array. Other shapes, such as a boolean, name no level.
func reasoningEfforts(raw json.RawMessage) []string {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	var obj struct {
		Effort []string `json:"effort"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		return normalizeEfforts(obj.Effort)
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return normalizeEfforts(list)
	}
	return nil
}

// declaredReasoningEfforts reads the level lists a gateway may send beside
// reasoning, as Magpie does with reasoning_levels and
// supported_reasoning_levels.
func declaredReasoningEfforts(m wireModel) []string {
	for _, raw := range []json.RawMessage{m.ReasoningLevels, m.ReasoningEfforts, m.ReasoningOptions, m.SupportedReasoningLevels} {
		if levels := parseReasoningLevels(raw); len(levels) > 0 {
			return levels
		}
	}
	return nil
}

// parseReasoningLevels reads a level list in the shapes gateways use: names,
// objects naming an effort, or OpenCode's reasoning_options objects with
// values.
func parseReasoningLevels(raw json.RawMessage) []string {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil
	}
	var values []string
	for _, item := range items {
		var name string
		if err := json.Unmarshal(item, &name); err == nil {
			values = append(values, name)
			continue
		}
		var obj struct {
			Effort string            `json:"effort"`
			Level  string            `json:"level"`
			Value  string            `json:"value"`
			Values []json.RawMessage `json:"values"`
		}
		if err := json.Unmarshal(item, &obj); err != nil {
			continue
		}
		values = append(values, obj.Effort, obj.Level, obj.Value)
		for _, raw := range obj.Values {
			var name string
			if err := json.Unmarshal(raw, &name); err == nil {
				values = append(values, name)
			} else if string(raw) == "null" {
				values = append(values, "none")
			}
		}
	}
	return normalizeEfforts(values)
}

// normalizeEfforts keeps the catalog's order, dropping duplicates and the
// default, which is the choice before any level.
func normalizeEfforts(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || value == "default" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	return out
}
