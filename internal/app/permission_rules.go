package app

import (
	"sync"

	"lingzhu/internal/assistant/permission"
)

// ruleBook holds remembered tool approvals under one lock.
type ruleBook struct {
	mu         sync.Mutex
	savedRules []permission.Rule
}

// check evaluates a request against the default and saved rules.
func (b *ruleBook) check(req permission.Request) permission.Effect {
	b.mu.Lock()
	saved := append([]permission.Rule(nil), b.savedRules...)
	b.mu.Unlock()
	return permission.Check(permission.Defaults(), saved, req)
}

// remember appends remembered approvals.
func (b *ruleBook) remember(rules []permission.Rule) {
	b.mu.Lock()
	b.savedRules = append(b.savedRules, rules...)
	b.mu.Unlock()
}

// snapshot copies the remembered approvals.
func (b *ruleBook) snapshot() []permission.Rule {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]permission.Rule(nil), b.savedRules...)
}

// delete removes one remembered approval.
func (b *ruleBook) delete(action, resource string) {
	b.mu.Lock()
	kept := b.savedRules[:0]
	for _, rule := range b.savedRules {
		if rule.Action != action || rule.Resource != resource {
			kept = append(kept, rule)
		}
	}
	b.savedRules = kept
	b.mu.Unlock()
}

// load replaces the remembered approvals.
func (b *ruleBook) load(rules []permission.Rule) {
	b.mu.Lock()
	b.savedRules = append([]permission.Rule(nil), rules...)
	b.mu.Unlock()
}
