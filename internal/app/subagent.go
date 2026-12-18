package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/convqueue"
	"lingzhu/internal/assistant/permission"
	subagentcore "lingzhu/internal/assistant/subagent"
	"lingzhu/internal/ui/viewmodel"
	"lingzhu/internal/workspace/tool"
)

// subagentHandler runs a task in a read-only conversation under parent, continuing the session when one is named.
func (a *App) subagentHandler(parent *agent.Conversation) func(context.Context, tool.SubagentRequest) (string, error) {
	return func(ctx context.Context, req tool.SubagentRequest) (string, error) {
		report := func(line string) {
			agent.ReportToolProgress(ctx, agent.ToolProgress{Output: line})
		}
		if req.SessionID != "" {
			child, err := a.subagents.Take(parent.ID, req.SessionID)
			if err != nil {
				return "", err
			}
			return a.runSubagentCall(ctx, parent, req, child, req.SessionID, report)
		}
		id := subagentcore.NewID()
		child := a.subagents.NewChild(parent.ID, id)
		return a.runSubagentCall(ctx, parent, req, child, id, report)
	}
}

// runSubagentCall runs one delegation on a registered child, in the foreground or detached.
func (a *App) runSubagentCall(ctx context.Context, parent *agent.Conversation, req tool.SubagentRequest, child *agent.Conversation, id string, report func(string)) (string, error) {
	if req.Background {
		return a.startBackgroundRun(parent, req, child, id)
	}
	text, err := a.continueSubagent(ctx, parent, req.Task, report, child)
	a.subagents.FinishRun(id)
	if err != nil {
		return "", err
	}
	return text + "\n(sessionID: " + id + ")", nil
}

// startBackgroundRun registers a detached run on child and returns at once.
func (a *App) startBackgroundRun(parent *agent.Conversation, req tool.SubagentRequest, child *agent.Conversation, id string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	rec := &subagentcore.Background{
		ID: id, ParentID: parent.ID, Description: req.Description,
		Task: req.Task, CallID: req.CallID, Cancel: cancel,
	}
	a.subagents.Track(rec)
	go func() {
		report, err := a.continueSubagent(ctx, parent, req.Task, nil, child)
		cancel()
		a.subagents.FinishRun(id)
		a.subagentDone(rec, report, err)
	}()
	return fmt.Sprintf("The subagent is working in the background (sessionID: %s). You will receive its report as a background result when it finishes. Do not poll or duplicate its work.", id), nil
}

// runSubagent sends one task to a fresh child conversation that can only read, and waits for its last reply.
func (a *App) runSubagent(parentCtx context.Context, parent *agent.Conversation, task string, report func(string)) (string, error) {
	id := subagentcore.NewID()
	child := a.subagents.NewChild(parent.ID, id)
	text, err := a.continueSubagent(parentCtx, parent, task, report, child)
	a.subagents.FinishRun(id)
	return text, err
}

// continueSubagent sends one task to child, which can only read, and waits for its last reply.
func (a *App) continueSubagent(parentCtx context.Context, parent *agent.Conversation, task string, report func(string), child *agent.Conversation) (string, error) {
	child.Workspace = parent.Workspace
	ref := a.modelRef(parent)
	child.ModelProvider = ref.Provider
	child.ModelID = ref.Model
	child.ReasoningEffort = a.reasoningEffort(parent)
	child.Mode = agent.ModePlan
	model := a.modelFor(child)
	if model == nil {
		return "", fmt.Errorf("no model is configured for the subagent")
	}
	runtime := tool.NewRuntime(child.Workspace, child.SessionID, func(ctx context.Context, req permission.Request) error {
		return a.authorizeTool(ctx, 0, req)
	})
	runtime.SetPlanMode(true)
	runtime.SetSearchProvider(a.searchProviderFor())
	runtime.SetSecretProvider(
		func() map[string]string { return a.envSecretValues(child.Workspace) },
		func(text string) string { return a.redactEnvSecrets(child.Workspace, text) },
	)
	if a.store != nil {
		runtime.SetOutputSaver(a.store.SaveOutput)
	}
	if a.instr != nil {
		workspace := child.Workspace
		runtime.SetNestedInstructionsWithFiles(func(path string) (string, []string) {
			return a.instr.NestedWithFiles(workspace, path)
		})
	}
	childSkills := a.skillsCatalog(child.Workspace)
	if len(childSkills.Skills()) > 0 {
		runtime.SetSkillLoader(func(id string) (string, bool) {
			return skillText(childSkills, id)
		})
	}
	contextWindow, maxOutput := a.modelLimits(child)
	done := make(chan struct{})
	var trail []string
	var trailMu sync.Mutex
	options := agent.SendOptions{
		Model:              model,
		Tools:              runtime,
		Request:            agent.MessageRequest{Provider: ref.Provider, Model: ref.Model, ReasoningEffort: child.ReasoningEffort},
		ContextWindow:      contextWindow,
		MaxOutput:          maxOutput,
		Plan:               true,
		Skills:             childSkills.PromptList(),
		Secrets:            a.envSecretPrompt(child.Workspace),
		Price:              func(tokens *agent.TokenUsage) float64 { return a.costOf(ref, tokens) },
		FormatError:        a.modelError,
		Instructions:       func() agent.InstructionSnapshot { return a.instructionSnapshot(child) },
		InstructionsNotice: func(change agent.InstructionChange) string { return a.instructionNotice(child.Workspace, change) },
		OnMessage: func(_ int, message *agent.Message) {
			if report == nil {
				return
			}
			if line := subagentActivityLine(message); line != "" {
				trailMu.Lock()
				if len(trail) == 0 || trail[len(trail)-1] != line {
					trail = append(trail, line)
					if len(trail) > 40 {
						trail = trail[len(trail)-40:]
					}
				}
				joined := strings.Join(trail, "\n")
				trailMu.Unlock()
				report(joined)
			}
		},
		OnFinish: func() { close(done) },
	}
	ctx, cancel := context.WithTimeout(parentCtx, 15*time.Minute)
	defer cancel()
	if !child.Send(task, options) {
		return "", fmt.Errorf("the subagent refused the task")
	}
	stopped := false
	select {
	case <-done:
	case <-ctx.Done():
		child.Stop()
		stopped = true
		<-done
	}
	for _, m := range slices.Backward(child.Messages) {
		if m.Role != agent.RoleAssistant {
			continue
		}
		if stopped {
			return "", ctx.Err()
		}
		if m.Err != "" {
			return "", fmt.Errorf("the subagent failed: %s", m.Err)
		}
		if text := strings.TrimSpace(m.Text); text != "" {
			return text, nil
		}
		return "", fmt.Errorf("the subagent returned no text")
	}
	return "", fmt.Errorf("the subagent returned no text")
}

// subagentActivityLine names the last tool call a child message made, for the parent's live row.
func subagentActivityLine(m *agent.Message) string {
	for _, part := range slices.Backward(m.Parts) {
		if part.Type != agent.PartTool {
			continue
		}
		summary := viewmodel.ToolSummary(part.Tool, part.Input)
		if summary == "" {
			return part.Tool
		}
		return part.Tool + " " + summary
	}
	return ""
}

// subagentDone schedules a finished background subagent's report for the UI thread.
func (a *App) subagentDone(rec *subagentcore.Background, report string, err error) {
	a.postEvent(subagentDoneEvent{rec: rec, report: report, err: err})
}

// applySubagentDone puts a finished background subagent's report before its parent.
func (a *App) applySubagentDone(rec *subagentcore.Background, report string, err error) {
	quiet := a.subagents.Finish(rec)
	if a.closed || quiet {
		return
	}
	conv := a.conversation(rec.ParentID)
	if conv == nil || conv.Closed {
		return
	}
	linked := a.finishSubagentCall(conv, rec, report, err)
	text, card := a.subagentNotice(rec, report, err, !linked)
	if conv.Busy() {
		a.queues.AddNotice(conv.ID, convqueue.Notice{Text: text, Card: card})
		return
	}
	if !a.wake(conv, text, card) {
		a.queues.AddNotice(conv.ID, convqueue.Notice{Text: text, Card: card})
	}
}

// finishSubagentCall puts how a background subagent ended under the call that started it.
func (a *App) finishSubagentCall(conv *agent.Conversation, rec *subagentcore.Background, report string, err error) bool {
	if rec.CallID == "" || conv.Busy() {
		return false
	}
	for pos, m := range conv.Messages {
		for i := range m.Parts {
			part := &m.Parts[i]
			if part.Type != agent.PartTool || part.ToolCallID != rec.CallID {
				continue
			}
			if err != nil {
				part.Output = err.Error()
			} else {
				part.Output = report
			}
			part.CompletedAt = time.Now().UnixMilli()
			a.saveMessageNow(conv.ID, pos, m)
			return true
		}
	}
	return false
}

// subagentNotice is the timeline text and card for a finished background subagent.
func (a *App) subagentNotice(rec *subagentcore.Background, report string, err error, withOutput bool) (string, *agent.NoticeCard) {
	label := rec.Description
	if label == "" {
		label = a.text.ToolSubagent()
	}
	outcome := agent.NoticeDone
	var status string
	switch {
	case err == nil:
		status = a.text.SubagentDone()
	case isCanceledErr(err):
		status = a.text.SubagentStopped(err.Error())
		outcome = agent.NoticeStopped
	default:
		status = a.text.SubagentFailed(err.Error())
		outcome = agent.NoticeFailed
	}
	text := status + "\n" + rec.Task
	if withOutput && err == nil {
		if preview := clipText(strings.TrimSpace(report), 4000); preview != "" {
			text += "\n\n" + preview
		}
	}
	card := &agent.NoticeCard{
		Kind:    agent.NoticeSubagent,
		Title:   label,
		Command: rec.Task,
		CallID:  rec.CallID,
		Outcome: outcome,
	}
	if withOutput && err == nil {
		card.Output = clipText(strings.TrimSpace(report), 4000)
	}
	return text, card
}

func isCanceledErr(err error) bool {
	return errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)
}

// cancelSubagent stops one of conv's background subagents by id and says how it ended.
func (a *App) cancelSubagent(conv *agent.Conversation, id string) tool.CancelOutcome {
	switch a.subagents.Cancel(conv.ID, id) {
	case subagentcore.OutcomeCancelled:
		return tool.OutcomeCancelled
	case subagentcore.OutcomeFinished:
		return tool.OutcomeFinished
	default:
		return tool.OutcomeMissing
	}
}

// stopBackgroundSubagents cancels every detached run, as the app closes.
func (a *App) stopBackgroundSubagents() {
	for _, rec := range a.subagents.StopAll() {
		rec.Cancel()
	}
}
