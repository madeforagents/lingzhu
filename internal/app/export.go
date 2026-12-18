package app

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"

	"github.com/egoist/mygo"
)

// exportFormats are the suffixes an exported conversation is saved under.
const (
	exportMarkdown = "md"
	exportJSON     = "json"
)

// exportMessage is one message as an export file carries it.
type exportMessage struct {
	ID        uint64             `json:"id"`
	Role      string             `json:"role"`
	Text      string             `json:"text,omitempty"`
	Parts     []agent.Part       `json:"parts,omitempty"`
	ToolCalls []agent.ToolCall   `json:"tool_calls,omitempty"`
	Meta      *agent.MessageMeta `json:"meta,omitempty"`
	Error     string             `json:"error,omitempty"`
}

// exportFile is a whole conversation as an export file carries it.
type exportFile struct {
	Title         string          `json:"title"`
	Workspace     string          `json:"workspace,omitempty"`
	ModelProvider string          `json:"model_provider,omitempty"`
	ModelID       string          `json:"model_id,omitempty"`
	ExportedAt    int64           `json:"exported_at"`
	Messages      []exportMessage `json:"messages"`
}

// exportRoleNames words a message role for an export file.
func exportRoleName(role agent.Role, user, assistant string) string {
	switch role {
	case agent.RoleUser:
		return user
	case agent.RoleAssistant:
		return assistant
	case agent.RoleNotice:
		return "notice"
	default:
		return "system"
	}
}

// buildExport renders a conversation as Markdown or JSON. Markdown keeps text and tool calls and leaves reasoning out.
func buildExport(conv *agent.Conversation, format, userLabel, assistantLabel string) (string, error) {
	file := exportFile{
		Title:         aTitle(conv),
		Workspace:     conv.Workspace,
		ModelProvider: conv.ModelProvider,
		ModelID:       conv.ModelID,
		ExportedAt:    time.Now().Unix(),
	}
	for _, m := range conv.Messages {
		file.Messages = append(file.Messages, exportMessage{
			ID:        m.ID,
			Role:      exportRoleName(m.Role, userLabel, assistantLabel),
			Text:      m.Text,
			Parts:     m.Parts,
			ToolCalls: m.ToolCalls,
			Meta:      m.Meta,
			Error:     m.Err,
		})
	}
	if format == exportJSON {
		data, err := json.MarshalIndent(file, "", "  ")
		if err != nil {
			return "", err
		}
		return string(data) + "\n", nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", file.Title)
	for _, m := range file.Messages {
		fmt.Fprintf(&b, "\n## %s\n", m.Role)
		if m.Role == "notice" {
			fmt.Fprintf(&b, "\n%s\n", m.Text)
			continue
		}
		wroteText := false
		for _, part := range m.Parts {
			switch part.Type {
			case agent.PartText:
				if strings.TrimSpace(part.Text) != "" {
					fmt.Fprintf(&b, "\n%s\n", part.Text)
					wroteText = true
				}
			case agent.PartTool:
				fmt.Fprintf(&b, "\n**%s**\n", part.Tool)
				if part.Input != "" {
					fmt.Fprintf(&b, "\n```json\n%s\n```\n", part.Input)
				}
				if part.Output != "" {
					fmt.Fprintf(&b, "\n```\n%s\n```\n", part.Output)
				}
				if part.Error != "" {
					fmt.Fprintf(&b, "\n%s\n", part.Error)
				}
			}
		}
		if !wroteText && m.Text != "" {
			fmt.Fprintf(&b, "\n%s\n", m.Text)
		}
		if m.Error != "" {
			fmt.Fprintf(&b, "\n%s\n", m.Error)
		}
	}
	return b.String(), nil
}

// aTitle is a conversation's own title without the view's wording, for export filenames and headings.
func aTitle(conv *agent.Conversation) string {
	if conv.Title != "" {
		return conv.Title
	}
	for _, m := range conv.Messages {
		if m.Role == agent.RoleUser && m.Text != "" {
			text := strings.Join(strings.Fields(m.Text), " ")
			runes := []rune(text)
			if len(runes) > 48 {
				runes = append(runes[:48], '…')
			}
			return string(runes)
		}
	}
	return "Lingzhu"
}

// exportName makes a filename-safe base from a title.
func exportName(title string) string {
	var b strings.Builder
	for _, r := range title {
		if strings.ContainsRune(`\/:*?"<>|`, r) || r < 0x20 {
			b.WriteRune('-')
		} else {
			b.WriteRune(r)
		}
	}
	name := strings.TrimSpace(b.String())
	runes := []rune(name)
	if len(runes) > 60 {
		name = string(runes[:60])
	}
	name = strings.Trim(name, "-. ")
	if name == "" {
		return "lingzhu-chat"
	}
	return name
}

// exportChat asks where to save a conversation and writes its export there.
func (a *App) exportChat(id uint64, format string) {
	conv := a.conversation(id)
	if conv == nil || a.Win == nil {
		return
	}
	content, err := buildExport(conv.View(), format, a.text.RoleUser(), a.text.RoleAssistant())
	if err != nil {
		a.chatErr = a.text.ErrExport() + err.Error()
		a.touchScopes(scopeSidebar)
		return
	}
	win := a.Win
	name := exportName(aTitle(conv.View())) + "." + format
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      win,
			DefaultPath: name,
		})
		if err != nil {
			a.postEvent(exportFinishedEvent{err: err})
			return
		}
		if path == "" {
			return
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			a.postEvent(exportFinishedEvent{err: err})
			return
		}
		a.postEvent(exportFinishedEvent{})
	}()
}

// applyExportFinished shows or clears an export error on the UI thread.
func (a *App) applyExportFinished(err error) {
	if err != nil {
		a.chatErr = a.text.ErrExport() + err.Error()
		return
	}
	a.chatErr = ""
}
