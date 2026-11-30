package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"lingzhu/internal/agent"
)

// migrateJSON imports the files earlier versions wrote, once, when their
// tables are empty. The files stay as a backup.
func (s *Store) migrateJSON(dir string) error {
	empty, err := s.empty("conversations")
	if err != nil {
		return err
	}
	if empty {
		data, err := os.ReadFile(filepath.Join(dir, chatsFile))
		switch {
		case err == nil:
			var old legacyChats
			if err := json.Unmarshal(data, &old); err != nil {
				return fmt.Errorf("store: read %s: %w", chatsFile, err)
			}
			if len(old.Conversations) > 0 {
				if err := s.SaveChats(old.chats()); err != nil {
					return err
				}
			}
		case !errors.Is(err, os.ErrNotExist):
			return err
		}
	}
	empty, err = s.empty("provider_configs")
	if err != nil {
		return err
	}
	if !empty {
		return nil
	}
	if err := s.migrateLegacySettings(); err != nil {
		return err
	}
	empty, err = s.empty("provider_configs")
	if err != nil {
		return err
	}
	if !empty {
		return nil
	}
	data, err := os.ReadFile(filepath.Join(dir, settingsFile))
	switch {
	case err == nil:
		var old legacySettings
		if err := json.Unmarshal(data, &old); err != nil {
			return fmt.Errorf("store: read %s: %w", settingsFile, err)
		}
		if old.BaseURL == "" || old.Model == "" {
			return nil
		}
		cfg := legacyConfig(old.BaseURL, old.Model)
		if err := s.SaveProvider(cfg); err != nil {
			return err
		}
		return nil
	case errors.Is(err, os.ErrNotExist):
		return nil
	default:
		return err
	}
}

// legacyChats is the shape of conversations.json before the database.
type legacyChats struct {
	Selected      uint64               `json:"selected"`
	Conversations []legacyConversation `json:"conversations"`
}

type legacyConversation struct {
	ID        uint64          `json:"id"`
	Title     string          `json:"title"`
	Draft     string          `json:"draft"`
	Messages  []legacyMessage `json:"messages"`
	UpdatedAt time.Time       `json:"updatedAt"`
}

type legacyMessage struct {
	ID   uint64     `json:"id"`
	Role agent.Role `json:"role"`
	Text string     `json:"text"`
	Done bool       `json:"done"`
	Err  string     `json:"err"`
}

// legacySettings is the shape of settings.json before the database.
type legacySettings struct {
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
}

// chats converts the JSON conversations to what the app uses.
func (old legacyChats) chats() Chats {
	out := Chats{Selected: old.Selected}
	for _, c := range old.Conversations {
		conv := &agent.Conversation{
			ID:        c.ID,
			Title:     c.Title,
			Draft:     c.Draft,
			UpdatedAt: c.UpdatedAt,
			SessionID: agent.NewSessionID(),
		}
		for _, m := range c.Messages {
			conv.Messages = append(conv.Messages, &agent.Message{
				ID:   m.ID,
				Role: m.Role,
				Text: m.Text,
				Done: m.Done,
				Err:  m.Err,
			})
		}
		conv.Normalize()
		out.Conversations = append(out.Conversations, conv)
	}
	return out
}

// empty reports whether table has no rows.
func (s *Store) empty(table string) (bool, error) {
	var count int
	if err := s.db.QueryRow("SELECT COUNT(*) FROM " + table).Scan(&count); err != nil {
		return false, err
	}
	return count == 0, nil
}
