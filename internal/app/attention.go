package app

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"lingzhu/internal/assistant/agent"

	"github.com/egoist/mygo"
)

// notificationPrefix starts the ID of every notification about a conversation.
const notificationPrefix = "lingzhu/chat/"

// desktopNotification is one message for the system's notification center.
type desktopNotification struct {
	ID             string
	Title          string
	Body           string
	Group          string
	ConversationID uint64
}

// loadNotificationChoice reads whether desktop notifications may show.
func (a *App) loadNotificationChoice() {
	if a.store == nil {
		return
	}
	enabled, err := a.store.LoadNotifications()
	if err != nil {
		a.loadErr = a.text.ErrLoadSettings() + err.Error()
		return
	}
	a.notifications = enabled
}

// setNotifications remembers whether desktop notifications may show.
func (a *App) setNotifications(enabled bool) {
	a.notifications = enabled
	if a.store != nil {
		if err := a.store.SaveNotifications(enabled); err != nil {
			a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		}
	}
	a.touchScopes(scopePreferences)
}

// turnFinished draws attention when a reply ends while the window is in the background.
func (a *App) turnFinished(conv *agent.Conversation) {
	if a.focused() {
		return
	}
	last := lastAssistantMessage(conv)
	failed, canceled := replyOutcome(last)
	if canceled {
		return
	}
	a.markAttention(conv.ID)
	if !a.notifications || a.notify == nil {
		return
	}
	body := a.text.NotificationReplyDone()
	if failed {
		body = a.text.NotificationReplyFailed()
	}
	a.notify(a.notificationFor(conv.ID, body))
}

// permissionWaiting draws attention when an approval waits while the window is in the background.
func (a *App) permissionWaiting(convID uint64) {
	a.waitingAttention(convID, a.text.NotificationApproval())
}

// questionWaiting draws attention when an answer waits while the window is in the background.
func (a *App) questionWaiting(convID uint64) {
	a.waitingAttention(convID, a.text.NotificationQuestion())
}

// secretWaiting draws attention when a secret prompt waits while the window is in the background.
func (a *App) secretWaiting(convID uint64) {
	a.waitingAttention(convID, a.text.NotificationSecret())
}

// waitingAttention shows a notification about a conversation that needs the user.
func (a *App) waitingAttention(convID uint64, body string) {
	conv := a.conversation(convID)
	if conv == nil || a.focused() {
		return
	}
	a.markAttention(convID)
	if !a.notifications || a.notify == nil {
		return
	}
	a.notify(a.notificationFor(convID, body))
}

// notificationFor describes one conversation's notification and how its click finds the chat.
func (a *App) notificationFor(convID uint64, body string) desktopNotification {
	id := strconv.FormatUint(convID, 10)
	conv := a.conversation(convID)
	title := a.text.RoleAssistant()
	if conv != nil {
		title = a.chatTitle(conv)
	}
	return desktopNotification{
		ID:             notificationPrefix + id,
		Title:          title,
		Body:           body,
		Group:          notificationPrefix + id,
		ConversationID: convID,
	}
}

// markAttention flashes the window and counts the conversation on its icon.
func (a *App) markAttention(id uint64) {
	if a.Win == nil {
		return
	}
	if a.attention == nil {
		a.attention = map[uint64]bool{}
	}
	if !a.attention[id] {
		a.attention[id] = true
		mygo.App.SetBadgeCount(len(a.attention))
	}
	a.Win.FlashFrame(true)
}

// forgetAttention drops a conversation that closed while its reply was unseen.
func (a *App) forgetAttention(id uint64) {
	if !a.attention[id] {
		return
	}
	delete(a.attention, id)
	if a.Win != nil {
		mygo.App.SetBadgeCount(len(a.attention))
	}
}

// ClearAttention marks what finished while the window was away as seen.
func (a *App) ClearAttention() {
	if a.Win == nil {
		return
	}
	a.attention = nil
	a.Win.FlashFrame(false)
	mygo.App.SetBadgeCount(0)
	mygo.ClearNotifications()
}

// revealConversation brings a conversation a notification names to the front.
func (a *App) revealConversation(id uint64) {
	a.postEvent(revealConversationEvent{id: id})
	a.Focus()
}

// showDesktopNotification hands a notification to the system; Show can wait for permission, so it runs off the UI thread.
func (a *App) showDesktopNotification(note desktopNotification) {
	if a.Win == nil || !mygo.NotificationsSupported() {
		return
	}
	n := mygo.NewNotification(mygo.NotificationOptions{
		ID:    note.ID,
		Title: note.Title,
		Body:  note.Body,
		Group: note.Group,
	})
	go func() {
		err := n.Show()
		a.postEvent(notificationResultEvent{err: err})
	}()
}

// applyNotificationResult records whether the system refused notifications.
func (a *App) applyNotificationResult(err error) {
	switch {
	case err == nil:
		if a.notificationsBlocked {
			a.notificationsBlocked = false
		}
	case errors.Is(err, mygo.ErrNotificationsDenied):
		a.notificationsBlocked = true
	}
}

// NotificationClicked opens the conversation a notification names, also one of an earlier run.
func (a *App) NotificationClicked(id string) {
	if !a.loaded {
		a.pendingNotification = id
		return
	}
	rest, ok := strings.CutPrefix(id, notificationPrefix)
	if !ok {
		return
	}
	convID, err := strconv.ParseUint(rest, 10, 64)
	if err != nil {
		return
	}
	a.revealConversation(convID)
}

// openPendingNotification opens the conversation whose notification launched the app.
func (a *App) openPendingNotification() {
	if a.pendingNotification == "" {
		return
	}
	id := a.pendingNotification
	a.pendingNotification = ""
	a.NotificationClicked(id)
}

// lastAssistantMessage returns a conversation's newest assistant reply.
func lastAssistantMessage(conv *agent.Conversation) *agent.Message {
	for _, m := range slices.Backward(conv.Messages) {
		if m.Role == agent.RoleAssistant {
			return m
		}
	}
	return nil
}

// replyOutcome says whether a reply failed and whether the user stopped it.
func replyOutcome(m *agent.Message) (failed, canceled bool) {
	if m == nil {
		return false, false
	}
	if m.Meta != nil && m.Meta.Error != nil {
		if m.Meta.Error.Kind == agent.ErrorCanceled {
			return false, true
		}
		return true, false
	}
	return m.Err != "", false
}
