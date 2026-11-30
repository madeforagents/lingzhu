package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"

	"lingzhu/internal/agent"
)

// LoadChats reads the conversations in sidebar order, their messages, and
// the chosen conversation. A reply that was streaming when the app quit
// comes back whole, and one that never got text goes.
func (s *Store) LoadChats() (Chats, error) {
	rows, err := s.db.Query(`SELECT id, title, draft, updated_at,
		model_provider, model_id, reasoning_effort, session_id, workspace, closed, temporary,
		queued_json, summary, summary_cutoff, instructions_json
		FROM conversations ORDER BY position`)
	if err != nil {
		return Chats{}, err
	}
	var out Chats
	byID := map[uint64]*agent.Conversation{}
	for rows.Next() {
		var (
			id           uint64
			title        string
			draft        string
			updated      int64
			provider     string
			model        string
			effort       string
			sessionID    string
			workspace    string
			closed       int
			temporary    int
			queued       string
			summary      string
			cutoff       uint64
			instructions string
		)
		if err := rows.Scan(&id, &title, &draft, &updated, &provider, &model, &effort, &sessionID, &workspace, &closed, &temporary, &queued, &summary, &cutoff, &instructions); err != nil {
			rows.Close()
			return Chats{}, err
		}
		if sessionID == "" {
			sessionID = agent.NewSessionID()
		}
		conv := &agent.Conversation{
			ID:                 id,
			Title:              title,
			Draft:              draft,
			UpdatedAt:          timeFromUnix(updated),
			ModelProvider:      provider,
			ModelID:            model,
			ReasoningEffort:    effort,
			SessionID:          sessionID,
			Workspace:          workspace,
			Closed:             closed != 0,
			Temporary:          temporary != 0,
			Queued:             stringList(queued),
			Summary:            summary,
			SummaryCutoff:      cutoff,
			InstructionDigests: digestMap(instructions),
		}
		out.Conversations = append(out.Conversations, conv)
		byID[id] = conv
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return Chats{}, err
	}
	rows.Close()

	messages, err := s.db.Query(`SELECT conversation_id, id, role, text, done, err_text, parts_json, meta_json
		FROM messages ORDER BY conversation_id, position`)
	if err != nil {
		return Chats{}, err
	}
	for messages.Next() {
		var (
			convID uint64
			id     uint64
			role   int
			text   string
			done   int
			errMsg string
			parts  string
			meta   string
		)
		if err := messages.Scan(&convID, &id, &role, &text, &done, &errMsg, &parts, &meta); err != nil {
			messages.Close()
			return Chats{}, err
		}
		conv := byID[convID]
		if conv == nil {
			continue
		}
		message := &agent.Message{
			ID:    id,
			Role:  agent.Role(role),
			Text:  text,
			Done:  done != 0,
			Err:   errMsg,
			Parts: textParts(parts),
			Meta:  messageMeta(meta),
		}
		// Parts are the record; SyncParts fills Text and ToolCalls from them.
		message.SyncParts()
		conv.Messages = append(conv.Messages, message)
	}
	if err := messages.Err(); err != nil {
		messages.Close()
		return Chats{}, err
	}
	messages.Close()

	var selected string
	err = s.db.QueryRow("SELECT value FROM app_state WHERE key = 'selected'").Scan(&selected)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return Chats{}, err
	default:
		out.Selected, _ = strconv.ParseUint(selected, 10, 64)
	}
	for _, conv := range out.Conversations {
		conv.Normalize()
	}
	return out, nil
}

// stringList reads a JSON string array.
func stringList(value string) []string {
	var out []string
	if err := json.Unmarshal([]byte(value), &out); err != nil {
		return nil
	}
	return out
}

// digestMap reads the instruction digests a conversation last saw.
func digestMap(value string) map[string]string {
	if value == "" || value == "null" {
		return nil
	}
	var out map[string]string
	if err := json.Unmarshal([]byte(value), &out); err != nil {
		return nil
	}
	return out
}

// textParts reads a message's parts.
func textParts(parts string) []agent.Part {
	var stored []agent.Part
	if err := json.Unmarshal([]byte(parts), &stored); err != nil {
		return nil
	}
	return stored
}

// messageMeta reads the model call recorded on a message.
func messageMeta(value string) *agent.MessageMeta {
	if value == "" || value == "{}" || value == "null" {
		return nil
	}
	var meta agent.MessageMeta
	if err := json.Unmarshal([]byte(value), &meta); err != nil {
		return nil
	}
	return &meta
}

// SaveChats writes the conversations and the chosen one. It updates what
// changed and removes what is gone, rather than replacing every row, so a
// long conversation is not rewritten each time a reply finishes.
func (s *Store) SaveChats(state Chats) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	live := make(map[uint64]*agent.Conversation, len(state.Conversations))
	for _, conv := range state.Conversations {
		live[conv.ID] = conv
	}
	if err := deleteGone(tx, live); err != nil {
		return err
	}
	for pos, conv := range state.Conversations {
		sessionID := conv.SessionID
		if sessionID == "" {
			sessionID = agent.NewSessionID()
			conv.SessionID = sessionID
		}
		queued, err := json.Marshal(conv.Queued)
		if err != nil {
			return err
		}
		instructions, err := json.Marshal(conv.InstructionDigests)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(
			`INSERT INTO conversations
			(id, position, title, draft, updated_at, model_provider, model_id, reasoning_effort, session_id, workspace, closed, temporary, queued_json, summary, summary_cutoff, instructions_json)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				position = excluded.position,
				title = excluded.title,
				draft = excluded.draft,
				updated_at = excluded.updated_at,
				model_provider = excluded.model_provider,
				model_id = excluded.model_id,
				reasoning_effort = excluded.reasoning_effort,
				session_id = excluded.session_id,
				workspace = excluded.workspace,
				closed = excluded.closed,
				temporary = excluded.temporary,
				queued_json = excluded.queued_json,
				summary = excluded.summary,
				summary_cutoff = excluded.summary_cutoff,
				instructions_json = excluded.instructions_json`,
			conv.ID, pos, conv.Title, conv.Draft, unixNano(conv.UpdatedAt),
			conv.ModelProvider, conv.ModelID, conv.ReasoningEffort, sessionID, conv.Workspace, boolInt(conv.Closed), boolInt(conv.Temporary),
			string(queued), conv.Summary, conv.SummaryCutoff, string(instructions),
		); err != nil {
			return err
		}
		for mpos, m := range conv.Messages {
			partsJSON, metaJSON, err := messageJSON(m)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(saveMessageSQL, conv.ID, m.ID, mpos, int(m.Role), m.Text, m.Done, m.Err, partsJSON, metaJSON); err != nil {
				return err
			}
		}
	}
	if _, err := tx.Exec(
		"INSERT INTO app_state (key, value) VALUES ('selected', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		strconv.FormatUint(state.Selected, 10),
	); err != nil {
		return err
	}
	return tx.Commit()
}

const saveMessageSQL = `INSERT INTO messages
	(conversation_id, id, position, role, text, done, err_text, parts_json, meta_json)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(conversation_id, id) DO UPDATE SET
		position = excluded.position,
		role = excluded.role,
		text = excluded.text,
		done = excluded.done,
		err_text = excluded.err_text,
		parts_json = excluded.parts_json,
		meta_json = excluded.meta_json`

// SaveMessage writes one message at a streaming boundary, leaving the rest of
// the conversation untouched, so a crash keeps the parts that finished.
func (s *Store) SaveMessage(conversationID uint64, position int, m *agent.Message) error {
	partsJSON, metaJSON, err := messageJSON(m)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(saveMessageSQL, conversationID, m.ID, position, int(m.Role), m.Text, m.Done, m.Err, partsJSON, metaJSON)
	return err
}

// messageJSON encodes the parts and model call recorded on a message.
func messageJSON(m *agent.Message) (partsJSON, metaJSON string, err error) {
	parts := m.Parts
	if len(parts) == 0 && m.Text != "" {
		parts = []agent.Part{{Type: agent.PartText, Text: m.Text}}
	}
	encodedParts, err := json.Marshal(parts)
	if err != nil {
		return "", "", err
	}
	if m.Meta != nil {
		encodedMeta, err := json.Marshal(m.Meta)
		if err != nil {
			return "", "", err
		}
		metaJSON = string(encodedMeta)
	}
	return string(encodedParts), metaJSON, nil
}

// deleteGone removes the conversations and messages a save no longer holds,
// leaving the rows that are still there in place.
func deleteGone(tx *sql.Tx, live map[uint64]*agent.Conversation) error {
	rows, err := tx.Query("SELECT id FROM conversations")
	if err != nil {
		return err
	}
	var gone []uint64
	for rows.Next() {
		var id uint64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		if _, ok := live[id]; !ok {
			gone = append(gone, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range gone {
		if _, err := tx.Exec("DELETE FROM conversations WHERE id = ?", id); err != nil {
			return err
		}
	}

	rows, err = tx.Query("SELECT conversation_id, id FROM messages")
	if err != nil {
		return err
	}
	type key struct {
		conv, message uint64
	}
	var stale []key
	for rows.Next() {
		var k key
		if err := rows.Scan(&k.conv, &k.message); err != nil {
			rows.Close()
			return err
		}
		conv := live[k.conv]
		if conv == nil || !holdsMessage(conv, k.message) {
			stale = append(stale, k)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, k := range stale {
		if _, err := tx.Exec("DELETE FROM messages WHERE conversation_id = ? AND id = ?", k.conv, k.message); err != nil {
			return err
		}
	}
	return nil
}

// holdsMessage reports whether conv still has a message with id.
func holdsMessage(conv *agent.Conversation, id uint64) bool {
	for _, m := range conv.Messages {
		if m.ID == id {
			return true
		}
	}
	return false
}

// SaveDraftText writes a conversation's composer text as it changes. A
// draft first typed in becomes a temporary conversation, so it comes back at
// the next launch; the first send promotes it to a saved session.
func (s *Store) SaveDraftText(conv *agent.Conversation, position int) error {
	sessionID := conv.SessionID
	if sessionID == "" {
		sessionID = agent.NewSessionID()
		conv.SessionID = sessionID
	}
	queued, err := json.Marshal(conv.Queued)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		`INSERT INTO conversations
		(id, position, title, draft, updated_at, model_provider, model_id, reasoning_effort, session_id, workspace, closed, temporary, queued_json, summary, summary_cutoff)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET draft = excluded.draft`,
		conv.ID, position, conv.Title, conv.Draft, unixNano(conv.UpdatedAt),
		conv.ModelProvider, conv.ModelID, conv.ReasoningEffort, sessionID, conv.Workspace, boolInt(conv.Closed), boolInt(conv.Temporary),
		string(queued), conv.Summary, conv.SummaryCutoff,
	)
	return err
}

// SaveSelected writes the conversation the sidebar chose.
func (s *Store) SaveSelected(id uint64) error {
	_, err := s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES ('selected', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		strconv.FormatUint(id, 10),
	)
	return err
}
