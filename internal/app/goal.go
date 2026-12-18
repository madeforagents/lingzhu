package app

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/convqueue"
	goalcore "lingzhu/internal/assistant/goal"
	"lingzhu/internal/locales"
)

const (
	goalStateKey = "goals"
)

const (
	goalActContinue = "continue"
	goalActPause    = "pause"
	goalActDone     = "done"
	goalActWait     = "wait"
)

// goalFor returns a copy of conv's goal state.
func (a *App) goalFor(convID uint64) (goalcore.State, bool) {
	return a.goals.Get(convID)
}

// setGoal stores a copy of goal for convID, or drops it when goal is nil.
func (a *App) setGoal(convID uint64, goal *goalcore.State) {
	a.goals.Set(convID, goal)
	a.saveGoals()
}

// clearGoal drops a conversation's goal and its wait timer.
func (a *App) clearGoal(convID uint64) {
	a.goals.StopTimer(convID)
	a.setGoal(convID, nil)
}

// saveGoals persists every goal state under one key.
func (a *App) saveGoals() {
	if a.store == nil {
		return
	}
	data, err := json.Marshal(a.goals.Snapshot())
	if err != nil {
		return
	}
	_ = a.store.SaveState(goalStateKey, string(data))
}

// loadGoals reads saved goal states, pausing ones a previous launch left active.
func (a *App) loadGoals() {
	if a.store == nil {
		return
	}
	text, ok, err := a.store.LoadState(goalStateKey)
	if err != nil || !ok || text == "" {
		return
	}
	var saved map[uint64]goalcore.State
	if err := json.Unmarshal([]byte(text), &saved); err != nil {
		return
	}
	if a.goals.Load(saved) {
		a.saveGoals()
	}
}

// goalCommand applies one /goal prompt to conv.
func (a *App) goalCommand(conv *agent.Conversation, rest string) {
	text := unquoteGoal(strings.TrimSpace(rest))
	goal, has := a.goalFor(conv.ID)
	switch {
	case text == "":
		if !has {
			a.chatErr = a.text.GoalUsage()
		} else {
			a.showGoalStatus(conv, goal)
		}
	case strings.EqualFold(text, "pause"):
		if !has || goal.Status != goalcore.StatusActive {
			a.chatErr = a.text.GoalNoActive()
		} else {
			a.pauseGoalState(conv, goal, "Paused by the user")
		}
	case strings.EqualFold(text, "resume"):
		if !has || goal.Status != goalcore.StatusPaused {
			a.chatErr = a.text.GoalNoPaused()
		} else {
			resumed := goal
			resumed.Status = goalcore.StatusActive
			resumed.Rounds = 1
			resumed.Stalls = 0
			resumed.Reason = ""
			resumed.UpdatedAt = time.Now().UnixMilli()
			a.setGoal(conv.ID, &resumed)
			a.goalKick(conv, resumed, []string{"The user resumed the goal."})
		}
	case strings.EqualFold(text, "clear"):
		if !has {
			a.chatErr = a.text.GoalNone()
		} else {
			a.clearGoal(conv.ID)
		}
	default:
		if len([]rune(text)) > goalcore.MaxObjective {
			a.chatErr = a.text.GoalTooLong()
			break
		}
		created := goalcore.State{
			ID:        goalcore.NewID(),
			Objective: text,
			Status:    goalcore.StatusActive,
			UpdatedAt: time.Now().UnixMilli(),
		}
		a.setGoal(conv.ID, &created)
		a.goalKick(conv, created, nil)
	}
	a.touchScopes(scopeConversation | scopeSidebar)
}

// showGoalStatus draws the goal's status line in the timeline, or as the error strip while busy.
func (a *App) showGoalStatus(conv *agent.Conversation, goal goalcore.State) {
	text := describeGoal(a.text, goal)
	if conv.Busy() {
		a.chatErr = text
		return
	}
	if conv.NoticeCard(text, a.goalCard(goal)) {
		a.saveChats()
		if pos := lastMessagePosition(conv); pos >= 0 {
			a.saveMessageAt(conv, pos)
		}
	}
}

// describeGoal says a goal's status, objective and latest reason in the interface's language.
func describeGoal(text locales.Messages, goal goalcore.State) string {
	status := text.GoalActive()
	switch goal.Status {
	case goalcore.StatusPaused:
		status = text.GoalPaused()
	case goalcore.StatusComplete:
		status = text.GoalAchieved()
	}
	lines := []string{status + ": " + goal.Objective}
	if goal.Reason != "" {
		lines = append(lines, goal.Reason)
	}
	return strings.Join(lines, "\n")
}

// pauseGoalState marks a goal paused with a reason and draws its notice row.
func (a *App) pauseGoalState(conv *agent.Conversation, goal goalcore.State, reason string) {
	next := goal
	next.Status = goalcore.StatusPaused
	next.Reason = reason
	next.UpdatedAt = time.Now().UnixMilli()
	a.setGoal(conv.ID, &next)
	a.goals.StopTimer(conv.ID)
	if !conv.Busy() {
		a.goalNotice(conv, next)
	}
}

// goalNotice draws one goal event row in the timeline.
func (a *App) goalNotice(conv *agent.Conversation, goal goalcore.State) {
	text := describeGoal(a.text, goal)
	if conv.NoticeCard(text, a.goalCard(goal)) {
		a.saveChats()
		if pos := lastMessagePosition(conv); pos >= 0 {
			a.saveMessageAt(conv, pos)
		}
	}
}

// goalCard is the timeline card for a goal event.
func (a *App) goalCard(goal goalcore.State) *agent.NoticeCard {
	title := a.text.GoalActive()
	switch goal.Status {
	case goalcore.StatusPaused:
		title = a.text.GoalPaused()
	case goalcore.StatusComplete:
		title = a.text.GoalAchieved()
	}
	return &agent.NoticeCard{
		Kind:    agent.NoticeGoal,
		Title:   title,
		Command: clipText(goal.Objective, 200),
		Output:  clipText(goal.Reason, 1_000),
		Outcome: agent.NoticeDone,
	}
}

// goalKick starts the model on a fresh or resumed goal, now or after the running reply.
func (a *App) goalKick(conv *agent.Conversation, goal goalcore.State, feedback []string) {
	prompt := goalcore.KickoffPrompt(goal.Objective)
	if feedback != nil {
		prompt = goalcore.ContinuationPrompt(goal, feedback)
	}
	card := a.goalCard(goal)
	if !conv.Busy() && a.wake(conv, prompt, card) {
		a.markGoalRound(conv.ID, goal.ID)
		return
	}
	if conv.Busy() {
		a.queues.AddNotice(conv.ID, convqueue.Notice{Text: prompt, Card: card})
		return
	}
	if conv.NoticeCard(prompt, card) {
		a.saveChats()
		if pos := lastMessagePosition(conv); pos >= 0 {
			a.saveMessageAt(conv, pos)
		}
	}
	a.markGoalRound(conv.ID, goal.ID)
}

// markGoalRound remembers where the latest kickoff or continuation sits in the history.
func (a *App) markGoalRound(convID uint64, goalID string) {
	conv := a.conversation(convID)
	if conv == nil {
		return
	}
	a.goals.MarkRound(convID, goalID, len(conv.Messages))
	a.saveGoals()
}

// goalIdle judges an active goal once its conversation would otherwise sit idle.
func (a *App) goalIdle(conv *agent.Conversation) {
	goal, ok := a.goalFor(conv.ID)
	if !ok || goal.Status != goalcore.StatusActive {
		return
	}
	failed, canceled := replyOutcome(lastAssistantMessage(conv))
	if canceled {
		a.pauseGoalState(conv, goal, "Stopped by the user")
		return
	}
	if failed {
		a.pauseGoalState(conv, goal, "The goal stopped after an error")
		return
	}
	if a.goalSubagentRunning(conv.ID) {
		a.armGoalWait(conv.ID)
		return
	}
	if goal.Rounds >= goalcore.MaxRounds {
		a.pauseGoalState(conv, goal, fmt.Sprintf("Reached the limit of %d rounds", goalcore.MaxRounds))
		return
	}
	model := a.modelFor(conv)
	if model == nil {
		a.pauseGoalState(conv, goal, "No model is configured for the goal reviewer")
		return
	}
	var shells []string
	for _, record := range a.runningJobs(conv.ID) {
		shells = append(shells, record.Command)
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer cancel()
		verdict, err := goalcore.Judge(ctx, model, conv, goal, shells)
		a.postEvent(goalVerdictEvent{conv: conv, goal: goal, verdict: verdict, err: err})
	}()
}

// applyGoalVerdictResult settles the judge's answer when the goal is still current and idle.
func (a *App) applyGoalVerdictResult(conv *agent.Conversation, goal goalcore.State, verdict goalcore.Verdict, err error) {
	if a.closed || a.conversation(conv.ID) != conv || conv.Busy() {
		return
	}
	latest, ok := a.goalFor(conv.ID)
	if !ok || latest.ID != goal.ID || latest.Status != goalcore.StatusActive {
		return
	}
	if err != nil {
		a.pauseGoalState(conv, latest, "The goal reviewer gave no usable verdict")
		return
	}
	a.applyGoalVerdict(conv, latest, verdict, goalcore.UsedTools(conv, latest))
}

// applyGoalVerdict stores a verdict's outcome and does its follow-up.
func (a *App) applyGoalVerdict(conv *agent.Conversation, goal goalcore.State, verdict goalcore.Verdict, usedTools bool) string {
	switch verdict.Verdict {
	case "done":
		next := goal
		next.Status = goalcore.StatusComplete
		next.Reason = verdict.Reason
		next.UpdatedAt = time.Now().UnixMilli()
		a.setGoal(conv.ID, &next)
		a.goals.StopTimer(conv.ID)
		a.goalNotice(conv, next)
		return goalActDone
	case "blocked", "paused":
		a.pauseGoalState(conv, goal, verdict.Reason)
		return goalActPause
	case "wait":
		a.armGoalWait(conv.ID)
		return goalActWait
	case "continue":
		stalled := goalcore.SameReason(goal.Reason, verdict.Reason) || !usedTools
		stalls := 0
		if stalled {
			stalls = goal.Stalls + 1
		}
		if stalls >= goalcore.MaxStalls {
			a.pauseGoalState(conv, goal, "Not making progress: "+verdict.Reason)
			return goalActPause
		}
		next := goal
		next.Rounds++
		next.Stalls = stalls
		next.Reason = verdict.Reason
		next.UpdatedAt = time.Now().UnixMilli()
		a.setGoal(conv.ID, &next)
		feedback := []string{verdict.Reason}
		if verdict.NextStep != "" {
			feedback = append(feedback, "Next step: "+verdict.NextStep)
		}
		a.wakeGoal(conv, next, feedback)
		return goalActContinue
	default:
		a.pauseGoalState(conv, goal, "The goal reviewer gave no usable verdict")
		return goalActPause
	}
}

// wakeGoal continues the model toward the goal with the reviewer's feedback.
func (a *App) wakeGoal(conv *agent.Conversation, goal goalcore.State, feedback []string) {
	prompt := goalcore.ContinuationPrompt(goal, feedback)
	card := a.goalCard(goal)
	if a.wake(conv, prompt, card) {
		a.markGoalRound(conv.ID, goal.ID)
		return
	}
	if conv.NoticeCard(prompt, card) {
		a.saveChats()
		if pos := lastMessagePosition(conv); pos >= 0 {
			a.saveMessageAt(conv, pos)
		}
	}
	a.markGoalRound(conv.ID, goal.ID)
}

// goalSubagentRunning reports whether a background subagent of conv is still running.
func (a *App) goalSubagentRunning(convID uint64) bool {
	a.subagentMu.Lock()
	defer a.subagentMu.Unlock()
	for _, rec := range a.subagents {
		if rec.parentID == convID {
			return true
		}
	}
	return false
}

// armGoalWait pauses a waiting goal when nothing runs for the wait limit.
func (a *App) armGoalWait(convID uint64) {
	a.goals.Arm(convID, goalcore.WaitLimit, func() {
		a.postEvent(goalWaitExpiredEvent{convID: convID})
	})
}

// applyGoalWaitExpired pauses a goal that waited too long for background work.
func (a *App) applyGoalWaitExpired(convID uint64) {
	if a.closed {
		return
	}
	conv := a.conversation(convID)
	if conv == nil || conv.Busy() {
		return
	}
	if goal, ok := a.goalFor(convID); ok && goal.Status == goalcore.StatusActive {
		a.pauseGoalState(conv, goal, "Nothing ran for 30 minutes while the goal waited on background work")
	}
}

// unquoteGoal strips one pair of surrounding quotes from a /goal argument.
func unquoteGoal(text string) string {
	if len(text) < 2 {
		return text
	}
	pairs := map[rune]rune{'"': '"', '\'': '\'', '“': '”', '「': '」'}
	runes := []rune(text)
	if closeQuote, ok := pairs[runes[0]]; ok && runes[len(runes)-1] == closeQuote {
		return strings.TrimSpace(string(runes[1 : len(runes)-1]))
	}
	return text
}
