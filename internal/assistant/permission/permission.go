// Package permission decides whether a tool call may run, mirroring opencode's rules: the last matching rule wins, and saved approvals settle a request that would otherwise ask.
package permission

import (
	"errors"
	"path"
	"runtime"
	"strings"
)

// Effect is what a rule or a request decides.
type Effect string

const (
	Allow Effect = "allow"
	Ask   Effect = "ask"
	Deny  Effect = "deny"
)

// Decision is the user's answer to a request that asked.
type Decision int

const (
	DenyOnce Decision = iota
	AllowOnce
	AllowAlways
)

// ErrDenied says a tool call was refused.
var ErrDenied = errors.New("permission denied")

// Rule lets or refuses an action on resources matching Resource. "*" and "?" are wildcards.
type Rule struct {
	Action   string
	Resource string
	Effect   Effect
}

// Request is one tool action to check. Save lists the patterns an "always" answer remembers; empty falls back to Resources.
type Request struct {
	Action    string
	Resources []string
	Save      []string
}

// Defaults are the rules the app starts with, as opencode's: every action is allowed, except writing outside the workspace and reading env files, which ask.
func Defaults() []Rule {
	return []Rule{
		{Action: "read", Resource: "*", Effect: Allow},
		{Action: "read", Resource: "*.env", Effect: Ask},
		{Action: "read", Resource: "*.env.*", Effect: Ask},
		{Action: "read", Resource: "*.env.example", Effect: Allow},
		{Action: "glob", Resource: "*", Effect: Allow},
		{Action: "grep", Resource: "*", Effect: Allow},
		{Action: "edit", Resource: "*", Effect: Allow},
		{Action: "shell", Resource: "*", Effect: Allow},
		{Action: "webfetch", Resource: "*", Effect: Allow},
		{Action: "websearch", Resource: "*", Effect: Allow},
		{Action: "skill", Resource: "*", Effect: Allow},
		{Action: "subagent", Resource: "*", Effect: Allow},
		{Action: "git", Resource: "*", Effect: Allow},
		{Action: "external_directory", Resource: "*", Effect: Ask},
	}
}

// Check evaluates every resource and combines the results, deny first.
func Check(base, saved []Rule, req Request) Effect {
	effect := Allow
	for i, resource := range req.Resources {
		item := evaluate(base, req.Action, resource)
		if item == Ask {
			if evaluate(saved, req.Action, resource) == Allow {
				item = Allow
			} else if i < len(req.Save) && evaluate(saved, req.Action, req.Save[i]) == Allow {
				item = Allow
			}
		}
		switch item {
		case Deny:
			return Deny
		case Ask:
			effect = Ask
		}
	}
	return effect
}

// evaluate is the last matching rule's effect, or ask when none matches.
func evaluate(rules []Rule, action, resource string) Effect {
	effect := Ask
	for _, rule := range rules {
		if !match(rule.Action, action) {
			continue
		}
		if matchResource(rule.Action, rule.Resource, resource) {
			effect = rule.Effect
		}
	}
	return effect
}

// Saved returns the rules an "always" answer stores.
func Saved(req Request) []Rule {
	resources := req.Save
	if len(resources) == 0 {
		resources = req.Resources
	}
	rules := make([]Rule, 0, len(resources))
	for _, resource := range resources {
		if resource == "" {
			continue
		}
		rules = append(rules, Rule{Action: req.Action, Resource: resource, Effect: Allow})
	}
	return rules
}

// IsPath reports whether an action's resources are file paths, which match without case on Windows.
func IsPath(action string) bool {
	switch action {
	case "read", "edit", "external_directory":
		return true
	}
	return false
}

func matchResource(action, pattern, resource string) bool {
	if IsPath(action) && runtime.GOOS == "windows" {
		return matchFold(pattern, resource)
	}
	return match(pattern, resource)
}

// match matches a wildcard pattern where "*" is any run of characters and "?" is one.
func match(pattern, value string) bool {
	p, v := 0, 0
	star, mark := -1, 0
	for v < len(value) {
		if p < len(pattern) && pattern[p] == '*' {
			star = p
			mark = v
			p++
			continue
		}
		if p < len(pattern) && (pattern[p] == '?' || pattern[p] == value[v]) {
			p++
			v++
			continue
		}
		if star >= 0 {
			p = star + 1
			mark++
			v = mark
			continue
		}
		return false
	}
	for p < len(pattern) && pattern[p] == '*' {
		p++
	}
	return p == len(pattern)
}

func matchFold(pattern, value string) bool {
	return match(strings.ToLower(pattern), strings.ToLower(value))
}

// CleanResource normalizes a path resource for matching and storage.
func CleanResource(resource string) string {
	resource = strings.TrimSpace(resource)
	if resource == "" {
		return ""
	}
	return path.Clean(strings.ReplaceAll(resource, `\`, "/"))
}
