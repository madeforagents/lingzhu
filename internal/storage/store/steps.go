package store

import (
	"database/sql"
	"encoding/json"

	"lingzhu/internal/assistant/agent"
)

const saveStepSQL = `INSERT INTO llm_steps
	(conversation_id, id, message_id, kind, provider, model, reasoning_effort,
	 response_id, response_model, status, started_at, first_token_at, completed_at,
	 finish, raw_finish, input_tokens, output_tokens, reasoning_tokens,
	 cache_read, cache_write, cost, error_json)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(conversation_id, id) DO UPDATE SET
		message_id = excluded.message_id,
		kind = excluded.kind,
		provider = excluded.provider,
		model = excluded.model,
		reasoning_effort = excluded.reasoning_effort,
		response_id = excluded.response_id,
		response_model = excluded.response_model,
		status = excluded.status,
		started_at = excluded.started_at,
		first_token_at = excluded.first_token_at,
		completed_at = excluded.completed_at,
		finish = excluded.finish,
		raw_finish = excluded.raw_finish,
		input_tokens = excluded.input_tokens,
		output_tokens = excluded.output_tokens,
		reasoning_tokens = excluded.reasoning_tokens,
		cache_read = excluded.cache_read,
		cache_write = excluded.cache_write,
		cost = excluded.cost,
		error_json = excluded.error_json`

// SaveStep writes one model call, replacing the row a start saved.
func (s *Store) SaveStep(conversationID uint64, step *agent.Step) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := saveStepTx(tx, conversationID, step); err != nil {
		return err
	}
	return tx.Commit()
}

// saveStepTx writes one model call in tx.
func saveStepTx(tx *sql.Tx, conversationID uint64, step *agent.Step) error {
	errorJSON := ""
	if step.Error != nil {
		encoded, err := json.Marshal(step.Error)
		if err != nil {
			return err
		}
		errorJSON = string(encoded)
	}
	input, output, reasoning, cacheRead, cacheWrite := tokenCounts(step.Tokens)
	_, err := tx.Exec(saveStepSQL,
		conversationID, step.ID, step.MessageID, step.Kind, step.Provider, step.Model, step.ReasoningEffort,
		step.ResponseID, step.ResponseModel, step.Status, step.StartedAt, step.FirstTokenAt, step.CompletedAt,
		step.Finish, step.RawFinish, input, output, reasoning, cacheRead, cacheWrite, step.Cost, errorJSON,
	)
	return err
}

// LoadSteps reads a conversation's model calls in the order they ran.
func (s *Store) LoadSteps(conversationID uint64) ([]*agent.Step, error) {
	rows, err := s.db.Query(`SELECT id, message_id, kind, provider, model, reasoning_effort,
		response_id, response_model, status, started_at, first_token_at, completed_at,
		finish, raw_finish, input_tokens, output_tokens, reasoning_tokens,
		cache_read, cache_write, cost, error_json
		FROM llm_steps WHERE conversation_id = ? ORDER BY started_at, rowid`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var steps []*agent.Step
	for rows.Next() {
		step := &agent.Step{}
		var (
			input, output, reasoning, cacheRead, cacheWrite int
			errorJSON                                       string
		)
		if err := rows.Scan(
			&step.ID, &step.MessageID, &step.Kind, &step.Provider, &step.Model, &step.ReasoningEffort,
			&step.ResponseID, &step.ResponseModel, &step.Status, &step.StartedAt, &step.FirstTokenAt, &step.CompletedAt,
			&step.Finish, &step.RawFinish, &input, &output, &reasoning, &cacheRead, &cacheWrite,
			&step.Cost, &errorJSON,
		); err != nil {
			return nil, err
		}
		step.Tokens = tokenUsage(input, output, reasoning, cacheRead, cacheWrite)
		step.Error = messageError(errorJSON)
		steps = append(steps, step)
	}
	return steps, rows.Err()
}

// tokenCounts splits a usage record for storage.
func tokenCounts(tokens *agent.TokenUsage) (input, output, reasoning, cacheRead, cacheWrite int) {
	if tokens == nil {
		return 0, 0, 0, 0, 0
	}
	return tokens.Input, tokens.Output, tokens.Reasoning, tokens.CacheRead, tokens.CacheWrite
}

// tokenUsage rebuilds a usage record, keeping absent counts empty.
func tokenUsage(input, output, reasoning, cacheRead, cacheWrite int) *agent.TokenUsage {
	if input == 0 && output == 0 && reasoning == 0 && cacheRead == 0 && cacheWrite == 0 {
		return nil
	}
	return &agent.TokenUsage{
		Input: input, Output: output, Reasoning: reasoning,
		CacheRead: cacheRead, CacheWrite: cacheWrite,
	}
}

// messageError reads a structured error stored on a step.
func messageError(value string) *agent.MessageError {
	if value == "" || value == "null" {
		return nil
	}
	var failure agent.MessageError
	if err := json.Unmarshal([]byte(value), &failure); err != nil {
		return nil
	}
	return &failure
}
