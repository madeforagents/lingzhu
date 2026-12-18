package store

import "lingzhu/internal/assistant/agent"

// MessageSnapshot is one message to save at a streaming boundary.
type MessageSnapshot struct {
	ConversationID uint64
	Position       int
	Message        *agent.Message
}

// StepSnapshot is one model call snapshot to save.
type StepSnapshot struct {
	ConversationID uint64
	Step           *agent.Step
}

// SaveSnapshots writes messages and steps in one transaction, preserving the order of each slice.
func (s *Store) SaveSnapshots(messages []MessageSnapshot, steps []StepSnapshot) error {
	if len(messages) == 0 && len(steps) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, message := range messages {
		if err := saveMessageTx(tx, message.ConversationID, message.Position, message.Message); err != nil {
			return err
		}
	}
	for _, step := range steps {
		if err := saveStepTx(tx, step.ConversationID, step.Step); err != nil {
			return err
		}
	}
	return tx.Commit()
}
