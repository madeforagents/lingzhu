package agent

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
)

// ChatState is what the app keeps between runs: the chosen conversation
// and all of them.
type ChatState struct {
	Selected      uint64          `json:"selected"`
	Conversations []*Conversation `json:"conversations"`
}

const chatsFile = "conversations.json"

// LoadChats reads the conversations in dir. A missing file is no
// conversations. A reply that was streaming when the app quit comes back
// whole, and one that never got text goes.
func LoadChats(dir string) (ChatState, error) {
	var state ChatState
	if dir == "" {
		return state, nil
	}
	data, err := os.ReadFile(filepath.Join(dir, chatsFile))
	if errors.Is(err, os.ErrNotExist) {
		return state, nil
	}
	if err != nil {
		return ChatState{}, err
	}
	if err := json.Unmarshal(data, &state); err != nil {
		return ChatState{}, err
	}
	for _, conv := range state.Conversations {
		for _, m := range conv.Messages {
			m.Done = true
		}
		if n := len(conv.Messages); n > 0 {
			last := conv.Messages[n-1]
			if last.Role == RoleAssistant && last.Text == "" && last.Err == "" {
				conv.Messages = conv.Messages[:n-1]
			}
		}
	}
	return state, nil
}

// SaveChats writes the conversations in dir, replacing the file whole.
func SaveChats(dir string, state ChatState) error {
	if dir == "" {
		return errors.New("没有应用数据目录")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".conversations-*.json")
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name)
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(name, filepath.Join(dir, chatsFile))
}
