package app

import (
	"context"
	"errors"
	"time"

	"lingzhu/internal/agent"
	"lingzhu/internal/permission"
	"lingzhu/internal/tool"
)

// modelSupportsTools reports whether conv's model can call tools.
func (a *App) modelSupportsTools(conv *agent.Conversation) bool {
	ref := a.modelRef(conv)
	if ref.Provider == "" || ref.Model == "" {
		return false
	}
	cfg, ok := a.providerByID(ref.Provider)
	if !ok {
		return false
	}
	for _, model := range cfg.Models {
		if model.ID == ref.Model {
			return model.Tools
		}
	}
	return true
}

// toolRuntime offers the workspace's tools to conv.
func (a *App) toolRuntime(conv *agent.Conversation) agent.ToolExecutor {
	if conv.Workspace == "" {
		return nil
	}
	runtime := tool.NewRuntime(conv.Workspace, conv.SessionID, a.authorizeTool)
	if a.store != nil {
		runtime.SetOutputSaver(a.store.SaveOutput)
	}
	runtime.SetJobs(a.jobs, conv.ID)
	runtime.SetQuestionHandler(func(ctx context.Context, questions []tool.QuestionPrompt) ([][]string, error) {
		return a.askQuestions(ctx, questions)
	})
	return runtime
}

// outputText returns the full output kept under id, read once and kept for the views that show it.
func (a *App) outputText(id string) string {
	if a.store == nil || id == "" {
		return ""
	}
	if text, ok := a.view.outputs[id]; ok {
		return text
	}
	text, ok, err := a.store.LoadOutput(id)
	if err != nil || !ok {
		return ""
	}
	if a.view.outputs == nil {
		a.view.outputs = map[string]string{}
	}
	a.view.outputs[id] = text
	return text
}

// cleanToolOutput removes the full outputs kept longer than a week.
func (a *App) cleanToolOutput() {
	if a.store == nil {
		return
	}
	_ = a.store.CleanupOutputs(time.Now().Add(-7 * 24 * time.Hour))
}

// authorizeTool checks a tool request and asks the user when the rules do.
func (a *App) authorizeTool(ctx context.Context, req permission.Request) error {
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
	decision, err := a.askPermission(ctx, req)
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
}

// permissionPrompt is one request waiting for the user's answer.
type permissionPrompt struct {
	action    string
	resources []string
	save      []string
	reply     chan permission.Decision
}

// askPermission shows a request and waits for its answer.
func (a *App) askPermission(ctx context.Context, req permission.Request) (permission.Decision, error) {
	if a.permissionAnswer != nil {
		return a.permissionAnswer(req), nil
	}
	prompt := &permissionPrompt{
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

// enqueuePermission adds a prompt to the UI queue.
func (a *App) enqueuePermission(prompt *permissionPrompt) bool {
	if a.Win == nil {
		return false
	}
	a.update(func() {
		a.view.permissionQueue = append(a.view.permissionQueue, prompt)
		a.showNextPermission()
	})
	return true
}

// removePermission drops a prompt whose call was canceled.
func (a *App) removePermission(prompt *permissionPrompt) {
	a.update(func() {
		if a.view.permission == prompt {
			a.view.permission = nil
			a.view.permissionOpen = false
			a.showNextPermission()
			return
		}
		for i, queued := range a.view.permissionQueue {
			if queued == prompt {
				a.view.permissionQueue = append(a.view.permissionQueue[:i], a.view.permissionQueue[i+1:]...)
				break
			}
		}
	})
}

// showNextPermission opens the next request, if one waits.
func (a *App) showNextPermission() {
	if a.view.permission != nil {
		return
	}
	for len(a.view.permissionQueue) > 0 {
		next := a.view.permissionQueue[0]
		a.view.permissionQueue = a.view.permissionQueue[1:]
		a.view.permission = next
		a.view.permissionOpen = true
		return
	}
	a.view.permissionOpen = false
}

// decidePermission answers the open request.
func (a *App) decidePermission(decision permission.Decision) {
	prompt := a.view.permission
	if prompt == nil {
		return
	}
	a.view.permission = nil
	a.view.permissionOpen = false
	prompt.reply <- decision
	a.showNextPermission()
}
