package app

import (
	"context"
	"errors"

	"lingzhu/internal/assistant/permission"
)

// authorizeTool checks a tool request and asks the user when the rules do.
func (a *App) authorizeTool(ctx context.Context, convID uint64, req permission.Request) error {
	a.rulesMu.Lock()
	saved := append([]permission.Rule(nil), a.savedRules...)
	a.rulesMu.Unlock()
	effect := permission.Check(permission.Defaults(), saved, req)
	switch effect {
	case permission.Allow:
		return nil
	case permission.Deny:
		return permission.ErrDenied
	}
	decision, err := a.askPermission(ctx, convID, req)
	if err != nil {
		return err
	}
	switch decision {
	case permission.DenyOnce:
		return permission.ErrDenied
	case permission.AllowAlways:
		a.rememberRules(permission.Saved(req))
	}
	return nil
}

// rememberRules stores approvals in memory and the database.
func (a *App) rememberRules(rules []permission.Rule) {
	if len(rules) == 0 {
		return
	}
	a.rulesMu.Lock()
	a.savedRules = append(a.savedRules, rules...)
	a.rulesMu.Unlock()
	if a.store == nil {
		return
	}
	for _, rule := range rules {
		_ = a.store.SavePermissionRule(rule)
	}
	a.postEvent(preferencesChangedEvent{})
}

// savedRulesSnapshot returns the remembered approvals.
func (a *App) savedRulesSnapshot() []permission.Rule {
	a.rulesMu.Lock()
	defer a.rulesMu.Unlock()
	return append([]permission.Rule(nil), a.savedRules...)
}

// deleteSavedRule forgets one remembered approval, in memory and in the database.
func (a *App) deleteSavedRule(action, resource string) {
	a.rulesMu.Lock()
	kept := a.savedRules[:0]
	for _, rule := range a.savedRules {
		if rule.Action != action || rule.Resource != resource {
			kept = append(kept, rule)
		}
	}
	a.savedRules = kept
	a.rulesMu.Unlock()
	if a.store != nil {
		if err := a.store.DeletePermissionRule(action, resource); err != nil {
			a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		}
	}
	a.touchScopes(scopePreferences)
}

// permissionPrompt is one request waiting for the user's answer.
type permissionPrompt struct {
	convID    uint64
	action    string
	resources []string
	save      []string
	reply     chan permission.Decision
	gate      replyGate
}

// askPermission shows a request and waits for its answer.
func (a *App) askPermission(ctx context.Context, convID uint64, req permission.Request) (permission.Decision, error) {
	if a.permissionAnswer != nil {
		return a.permissionAnswer(req), nil
	}
	prompt := &permissionPrompt{
		convID:    convID,
		action:    req.Action,
		resources: append([]string(nil), req.Resources...),
		save:      append([]string(nil), req.Save...),
		reply:     make(chan permission.Decision, 1),
	}
	if !a.enqueuePermission(prompt) {
		return permission.DenyOnce, errors.New("no window for permission")
	}
	select {
	case decision := <-prompt.reply:
		return decision, nil
	case <-ctx.Done():
		a.removePermission(prompt)
		return permission.DenyOnce, ctx.Err()
	}
}

// enqueuePermission adds a prompt to the queue and shows it when no other prompt holds the dialog.
func (a *App) enqueuePermission(prompt *permissionPrompt) bool {
	if a.Win == nil {
		return false
	}
	a.postEvent(permissionEnqueuedEvent{prompt: prompt})
	return true
}

// removePermission drops a prompt whose call was canceled.
func (a *App) removePermission(prompt *permissionPrompt) {
	a.postEvent(permissionRemovedEvent{prompt: prompt})
}

// decidePermission answers the open request and opens the next prompt; a repeat press of one request is ignored.
func (a *App) decidePermission(decision permission.Decision) {
	prompt := a.permission.Current()
	if prompt == nil {
		return
	}
	attempt, ok := prompt.gate.begin()
	if !ok {
		return
	}
	prompt.gate.finish(attempt)
	a.permission.Take()
	prompt.reply <- decision
	a.touchScopes(scopePermission | scopeChat)
}
