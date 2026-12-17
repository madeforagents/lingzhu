package tool

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"regexp"
	"slices"
	"strings"
)

const secretRedactMinLength = 6

// SecretRequest asks the user for one environment secret.
type SecretRequest struct {
	Name   string
	Reason string
	Scope  string
}

// SecretResult reports whether a requested secret was saved or already existed.
type SecretResult struct {
	Name   string
	Scope  string
	Status string
}

// Secret statuses.
const (
	SecretStatusSet        = "set"
	SecretStatusAlreadySet = "already_set"
)

// SecretValue is one secret value the redactor scrubs from output.
type SecretValue struct {
	Name  string
	Value string
}

// SecretRedactor scrubs configured secret values from text.
type SecretRedactor struct {
	pattern      *regexp.Regexp
	replacements map[string]string
}

// NewSecretRedactor builds a redactor covering active and retired secret values keyed by name.
func NewSecretRedactor(values map[string]string, retired []SecretValue) *SecretRedactor {
	entries := make([]SecretValue, 0, len(values))
	for name, value := range values {
		entries = append(entries, SecretValue{Name: name, Value: value})
	}
	return NewSecretRedactorValues(entries, retired)
}

// NewSecretRedactorValues builds a redactor covering active and retired secret values, keeping duplicate names apart.
func NewSecretRedactorValues(values, retired []SecretValue) *SecretRedactor {
	replacements := map[string]string{}
	register := func(name, value string) {
		for _, variant := range secretVariants(value) {
			if _, exists := replacements[variant]; !exists {
				replacements[variant] = "[REDACTED:" + name + "]"
			}
		}
	}
	for _, entry := range values {
		register(entry.Name, entry.Value)
	}
	for _, entry := range retired {
		register(entry.Name, entry.Value)
	}
	if len(replacements) == 0 {
		return nil
	}
	needles := make([]string, 0, len(replacements))
	for needle := range replacements {
		needles = append(needles, needle)
	}
	slices.SortFunc(needles, func(a, b string) int {
		if len(a) != len(b) {
			return len(b) - len(a)
		}
		return strings.Compare(a, b)
	})
	quoted := make([]string, len(needles))
	for i, needle := range needles {
		quoted[i] = regexp.QuoteMeta(needle)
	}
	pattern, err := regexp.Compile(strings.Join(quoted, "|"))
	if err != nil {
		return nil
	}
	return &SecretRedactor{pattern: pattern, replacements: replacements}
}

// Text scrubs every known secret value in text.
func (r *SecretRedactor) Text(text string) string {
	if r == nil || r.pattern == nil || text == "" {
		return text
	}
	return r.pattern.ReplaceAllStringFunc(text, func(match string) string {
		if replacement, ok := r.replacements[match]; ok {
			return replacement
		}
		return "[REDACTED]"
	})
}

// secretVariants lists the forms a secret can appear in as plain or encoded text.
func secretVariants(value string) []string {
	if value == "" {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	add := func(candidate string) {
		if len([]rune(candidate)) < secretRedactMinLength || seen[candidate] {
			return
		}
		seen[candidate] = true
		out = append(out, candidate)
	}
	add(value)
	add(strings.TrimSpace(value))
	add(base64.StdEncoding.EncodeToString([]byte(value)))
	add(base64.RawURLEncoding.EncodeToString([]byte(value)))
	add(base64.StdEncoding.EncodeToString([]byte(value + "\n")))
	if encoded, err := json.Marshal(value); err == nil {
		add(string(encoded[1 : len(encoded)-1]))
	}
	encoded := strings.ReplaceAll(url.QueryEscape(value), "+", "%20")
	add(encoded)
	add(strings.ToLower(encoded))
	return out
}
