package app

import (
	"strconv"
	"testing"

	"lingzhu/internal/assistant/agent"
)

// A reply that ends while the window is away notifies the user.
func TestFinishedTurnNotifiesWhenAway(t *testing.T) {
	a := newTestApp(t)
	a.focused = func() bool { return false }
	var got []desktopNotification
	a.notify = func(n desktopNotification) { got = append(got, n) }
	conv := a.current()
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant, Text: "done", Done: true}}
	a.finishTurn(conv, false)
	if len(got) != 1 {
		t.Fatalf("notifications %+v", got)
	}
	if got[0].Body != a.text.NotificationReplyDone() {
		t.Errorf("body %q", got[0].Body)
	}
	if got[0].ConversationID != conv.ID {
		t.Errorf("conversation %d, want %d", got[0].ConversationID, conv.ID)
	}
}

// A reply the user stopped draws no notification.
func TestStoppedTurnDoesNotNotify(t *testing.T) {
	a := newTestApp(t)
	a.focused = func() bool { return false }
	var got []desktopNotification
	a.notify = func(n desktopNotification) { got = append(got, n) }
	conv := a.current()
	conv.Messages = []*agent.Message{{
		ID: 1, Role: agent.RoleAssistant, Done: true,
		Meta: &agent.MessageMeta{Error: &agent.MessageError{Kind: agent.ErrorCanceled}},
	}}
	a.finishTurn(conv, false)
	if len(got) != 0 {
		t.Errorf("notifications %+v", got)
	}
}

// A window in front needs no notification.
func TestFocusedTurnDoesNotNotify(t *testing.T) {
	a := newTestApp(t)
	a.focused = func() bool { return true }
	var got []desktopNotification
	a.notify = func(n desktopNotification) { got = append(got, n) }
	conv := a.current()
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant, Text: "done", Done: true}}
	a.finishTurn(conv, false)
	if len(got) != 0 {
		t.Errorf("notifications %+v", got)
	}
}

// Clicking a notification opens the conversation it names, even one that launched the app.
func TestNotificationClickOpensConversation(t *testing.T) {
	a := newTestApp(t)
	a.loaded = true
	conv := a.current()
	a.newChat()
	id := notificationPrefix + strconv.FormatUint(conv.ID, 10)
	a.NotificationClicked(id)
	if a.current() != conv {
		t.Errorf("current %+v, want %+v", a.current(), conv)
	}

	a.newChat()
	a.loaded = false
	a.NotificationClicked(id)
	if a.current() == conv {
		t.Error("click before loading changed the selection")
	}
	a.loaded = true
	a.openPendingNotification()
	if a.current() != conv {
		t.Errorf("after load current %+v, want %+v", a.current(), conv)
	}
}

// Turning notifications off keeps the finished turn from notifying.
func TestNotificationsOff(t *testing.T) {
	a := newTestApp(t)
	a.focused = func() bool { return false }
	a.notifications = false
	var got []desktopNotification
	a.notify = func(n desktopNotification) { got = append(got, n) }
	conv := a.current()
	conv.Messages = []*agent.Message{{ID: 1, Role: agent.RoleAssistant, Text: "done", Done: true}}
	a.finishTurn(conv, false)
	if len(got) != 0 {
		t.Errorf("notifications %+v", got)
	}
}
