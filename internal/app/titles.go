package app

import (
	"context"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
)

// titlePrompt asks the model for a conversation's title and nothing else.
const titlePrompt = "Write a short title for this conversation: at most 8 words, or 24 characters for CJK text. Reply with the title only, no quotes and no explanation."

// needsGeneratedTitle reports whether a conversation's title is still the clipped first message the model can do better.
func needsGeneratedTitle(conv *agent.Conversation) bool {
	if conv.TitleCustom || len(conv.Messages) < 2 {
		return false
	}
	users := 0
	var firstUser, firstReply string
	lastAssistantDone := false
	for _, m := range conv.Messages {
		switch m.Role {
		case agent.RoleUser:
			users++
			if firstUser == "" {
				firstUser = m.Text
			}
		case agent.RoleAssistant:
			if firstReply == "" {
				firstReply = m.Text
			}
			lastAssistantDone = m.Done && m.Err == ""
		}
	}
	if users != 1 || !lastAssistantDone || firstReply == "" {
		return false
	}
	// A short first message already titles the chat well; only a clipped one needs help.
	return len([]rune(strings.Join(strings.Fields(firstUser), " "))) > 24
}

// maybeGenerateTitle names a conversation from its first exchange, off the UI thread, when its title is still a clipped message.
func (a *App) maybeGenerateTitle(conv *agent.Conversation) {
	if !needsGeneratedTitle(conv) {
		return
	}
	model := a.modelFor(conv)
	if model == nil {
		return
	}
	var firstUser, firstReply string
	for _, m := range conv.Messages {
		if m.Role == agent.RoleUser && firstUser == "" {
			firstUser = m.Text
		}
		if m.Role == agent.RoleAssistant && firstReply == "" {
			firstReply = m.Text
		}
	}
	prompt := "First message:\n" + clipText(firstUser, 1000) + "\n\nFirst reply:\n" + clipText(firstReply, 1000)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		title, err := generateTitle(ctx, model, prompt)
		if err != nil || title == "" {
			return
		}
		a.postEvent(titleGeneratedEvent{conv: conv, title: title})
	}()
}

// applyGeneratedTitle gives a conversation its generated title when it is still current and uncustomized.
func (a *App) applyGeneratedTitle(conv *agent.Conversation, title string) {
	if a.closed || a.conversation(conv.ID) != conv || conv.TitleCustom {
		return
	}
	conv.Title = title
	conv.TitleCustom = true
	conv.UpdatedAt = time.Now()
	a.saveChats()
}

// generateTitle runs one small non-streaming-in-effect call and reads the title out of its chunks.
func generateTitle(ctx context.Context, model agent.Model, prompt string) (string, error) {
	ch, err := model.Stream(ctx, []agent.Message{
		{Role: agent.RoleSystem, Text: titlePrompt, Done: true},
		{Role: agent.RoleUser, Text: prompt, Done: true},
	}, nil)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	for chunk := range ch {
		if chunk.Err != nil {
			return "", chunk.Err
		}
		b.WriteString(chunk.Text)
	}
	return cleanTitle(b.String()), nil
}

// cleanTitle keeps the first line of a model's answer as a title: trimmed, unquoted, clipped.
func cleanTitle(text string) string {
	line, _, _ := strings.Cut(text, "\n")
	line = strings.TrimSpace(line)
	line = strings.Trim(line, `"'`+"`")
	line = strings.TrimSpace(line)
	runes := []rune(line)
	if len(runes) > 48 {
		line = string(runes[:48])
	}
	return line
}

// clipText clips text to at most n runes with an ellipsis.
func clipText(text string, n int) string {
	runes := []rune(text)
	if len(runes) > n {
		return string(runes[:n]) + "…"
	}
	return text
}
