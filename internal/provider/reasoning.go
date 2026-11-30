package provider

import (
	"encoding/json"
	"strings"
)

// reasoningSpec is a model's reasoning controls, normalized from the shapes
// catalogs use: models.dev v2's capabilities.reasoning, Magpie's level
// lists, ChatGPT's supported_reasoning_levels and Modal's reasoning_options.
type reasoningSpec struct {
	supported bool
	toggle    bool
	efforts   []string
	budget    *ReasoningBudget
}

// modelReasoning reads a model's reasoning controls from its metadata and
// the level lists some gateways return beside it.
func modelReasoning(m wireModel) reasoningSpec {
	out := reasoningMeta(reasoningRaw(m))
	if levels, listed := declaredReasoningEfforts(m); listed {
		out.supported = true
		// An empty list from one shape does not erase efforts the catalog
		// object already named.
		if len(levels) > 0 || len(out.efforts) == 0 {
			out.efforts = levels
		}
	}
	if !out.supported && looksLikeReasoningModel(m.ID) {
		out.supported = true
	}
	return out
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

// reasoningMeta reads the reasoning field itself: a bare boolean, or the
// catalog's object with its toggle, efforts and budget.
func reasoningMeta(raw json.RawMessage) reasoningSpec {
	if len(raw) == 0 || string(raw) == "null" {
		return reasoningSpec{}
	}
	var enabled bool
	if err := json.Unmarshal(raw, &enabled); err == nil {
		return reasoningSpec{supported: enabled}
	}
	var obj struct {
		Supported *bool            `json:"supported"`
		Toggle    bool             `json:"toggle"`
		Effort    []string         `json:"effort"`
		Budget    *ReasoningBudget `json:"budget"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return reasoningSpec{}
	}
	out := reasoningSpec{
		toggle:  obj.Toggle,
		efforts: normalizeEfforts(obj.Effort),
		budget:  obj.Budget,
	}
	out.supported = len(out.efforts) > 0 || out.toggle || out.budget != nil
	if obj.Supported != nil {
		out.supported = *obj.Supported
	}
	return out
}

// declaredReasoningEfforts reads the level lists a gateway may send beside
// reasoning, as Magpie does with reasoning_levels and
// supported_reasoning_levels. listed says one of them was present, so an
// empty list means the model offers no level.
func declaredReasoningEfforts(m wireModel) (efforts []string, listed bool) {
	for _, raw := range []json.RawMessage{m.ReasoningLevels, m.ReasoningEfforts, m.ReasoningOptions, m.SupportedReasoningLevels} {
		if len(raw) == 0 || string(raw) == "null" {
			continue
		}
		listed = true
		if len(efforts) == 0 {
			efforts = parseReasoningLevels(raw)
		}
	}
	return efforts, listed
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

// looksLikeReasoningModel recognizes reasoning families whose catalogs do
// not carry capability metadata.
func looksLikeReasoningModel(id string) bool {
	l := strings.ToLower(id)
	for _, word := range []string{"reason", "thinking", "o1", "o3", "o4", "gpt-5", "gpt-6", "deepseek-v4"} {
		if strings.Contains(l, word) {
			return true
		}
	}
	return false
}
