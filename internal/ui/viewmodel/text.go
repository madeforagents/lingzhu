package viewmodel

import (
	"encoding/json"
	"sort"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/locales"
	"lingzhu/internal/workspace/job"
	toolpkg "lingzhu/internal/workspace/tool"
)

// ChatTitle is what the sidebar and the chat header call a conversation: its first message, or a new chat until it has one.
func ChatTitle(conv *agent.Conversation, text locales.Messages) string {
	if conv.Title != "" {
		return conv.Title
	}
	return text.NewChatTitle()
}

// SearchResults lists matching conversations latest first, all of them while the query is empty.
func SearchResults(chats []*agent.Conversation, query string, text locales.Messages) []*agent.Conversation {
	query = strings.ToLower(strings.TrimSpace(query))
	out := make([]*agent.Conversation, 0, len(chats))
	for _, conv := range chats {
		if query == "" ||
			strings.Contains(strings.ToLower(ChatTitle(conv, text)), query) ||
			MessageHolds(conv, query) {
			out = append(out, conv)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out
}

// MessageHolds reports whether one of conv's messages holds the lower-case query.
func MessageHolds(conv *agent.Conversation, query string) bool {
	for _, m := range conv.Messages {
		if strings.Contains(strings.ToLower(m.Text), query) {
			return true
		}
	}
	return false
}

// RelativeTime says how long ago t was, as OpenCode's session rows do.
func RelativeTime(t, now time.Time, text locales.Messages) string {
	if t.IsZero() {
		return ""
	}
	elapsed := now.Sub(t)
	switch {
	case elapsed < time.Minute:
		return text.TimeJustNow()
	case elapsed < time.Hour:
		return text.TimeMinutesAgo(int(elapsed / time.Minute))
	case elapsed < 24*time.Hour:
		return text.TimeHoursAgo(int(elapsed / time.Hour))
	case elapsed < 7*24*time.Hour:
		return text.TimeDaysAgo(int(elapsed / (24 * time.Hour)))
	}
	return t.Format("2006-01-02")
}

// ToolLabel names a tool in the interface.
func ToolLabel(name string, text locales.Messages) string {
	if server, _, ok := toolpkg.MCPServerOf(name); ok {
		return text.ToolMCP() + " " + server
	}
	switch name {
	case "read":
		return text.ToolRead()
	case "glob":
		return text.ToolGlob()
	case "grep":
		return text.ToolGrep()
	case "edit":
		return text.ToolEdit()
	case "write":
		return text.ToolWrite()
	case "patch":
		return text.ToolPatch()
	case "cancel":
		return text.ToolCancel()
	case "shell":
		return text.ToolShell()
	case "webfetch":
		return text.ToolWebFetch()
	case "websearch":
		return text.ToolWebSearch()
	case "git":
		return text.ToolGit()
	case "skill":
		return text.ToolSkill()
	case "subagent":
		return text.ToolSubagent()
	case "question":
		return text.ToolQuestion()
	case "tool_search":
		return text.ToolSearch()
	case "request_secret":
		return text.ToolRequestSecret()
	case "":
		return text.ToolOther()
	}
	return name
}

// ToolSummary is the short argument a tool row shows beside its name.
func ToolSummary(name, input string) string {
	if _, tool, ok := toolpkg.MCPServerOf(name); ok {
		return tool
	}
	switch name {
	case "question":
		var asked struct {
			Questions []toolpkg.QuestionPrompt `json:"questions"`
		}
		if err := json.Unmarshal([]byte(input), &asked); err == nil && len(asked.Questions) > 0 {
			return asked.Questions[0].Question
		}
		return ""
	}
	for _, key := range toolpkg.Describe(name).Summary {
		if value := InputValue(input, key); value != "" {
			value = strings.ReplaceAll(value, "\r\n", " ")
			value = strings.ReplaceAll(value, "\n", " ")
			return strings.ReplaceAll(value, "\r", " ")
		}
	}
	return ""
}

// InputValue reads a string argument of a tool call, without the line breaks around it.
func InputValue(input, key string) string {
	var values map[string]any
	if err := json.Unmarshal([]byte(input), &values); err != nil {
		return ""
	}
	value, _ := values[key].(string)
	return strings.Trim(value, "\r\n")
}

// TrimToolText drops the trailing line breaks a tool leaves after its last line.
func TrimToolText(text string) string {
	return strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
}

// PermissionAction names what a request wants in the interface's language.
func PermissionAction(action string, text locales.Messages) string {
	switch action {
	case "read":
		return text.PermissionRead()
	case "glob":
		return text.PermissionGlob()
	case "grep":
		return text.PermissionGrep()
	case "edit":
		return text.PermissionEdit()
	case "shell":
		return text.PermissionShell()
	case "webfetch":
		return text.PermissionWebFetch()
	case "external_directory":
		return text.PermissionExternal()
	default:
		return text.PermissionOther()
	}
}

// BackgroundLabel says how a background command ended in one word.
func BackgroundLabel(record job.Record, text locales.Messages) string {
	switch record.Status {
	case job.Done:
		return text.BackgroundFinished()
	case job.Failed:
		return text.BackgroundFailedLine()
	default:
		return text.BackgroundStoppedLine()
	}
}

// BackgroundStatus says how a background command ended.
func BackgroundStatus(record job.Record, text locales.Messages) string {
	switch record.Status {
	case job.Done:
		return text.BackgroundDone(record.ExitCode)
	case job.Failed:
		return text.BackgroundFailed(record.Error)
	default:
		reason := record.Error
		if reason == "" {
			reason = string(record.Status)
		}
		return text.BackgroundStopped(reason)
	}
}

// BackgroundNotice says how a background command ended; withOutput adds what it printed.
func BackgroundNotice(record job.Record, withOutput bool, text locales.Messages) string {
	var b strings.Builder
	b.WriteString(BackgroundStatus(record, text))
	b.WriteString("\n")
	b.WriteString(record.Command)
	if withOutput {
		if preview := strings.TrimSpace(record.Preview); preview != "" {
			b.WriteString("\n\n")
			b.WriteString(preview)
		}
	}
	if record.OutputID != "" {
		b.WriteString("\n\n")
		b.WriteString(text.ToolOutputKept())
	}
	return b.String()
}
