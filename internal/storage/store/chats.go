package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"

	"lingzhu/internal/assistant/agent"
)

// LoadChats reads the conversations in sidebar order, their messages, and the chosen conversation. A reply that was streaming when the app quit comes back whole, and one that never got text goes.
func (s *Store) LoadChats() (Chats, error) {
	rows, err := s.db.Query(`SELECT id, title, draft, updated_at,
		model_provider, model_id, reasoning_effort, session_id, workspace, closed, temporary,
		queued_json, summary, summary_cutoff, instructions_json,
		instructions_base, instructions_text, skills_base, skills_text, mode, title_custom,
		native_window, native_provider, native_model, active_tools_json, tool_digests_json
		FROM conversations ORDER BY position`)
	if err != nil {
		return Chats{}, err
	}
	var out Chats
	byID := map[uint64]*agent.Conversation{}
	for rows.Next() {
		var (
			id               uint64
			title            string
			draft            string
			updated          int64
			provider         string
			model            string
			effort           string
			sessionID        string
			workspace        string
			closed           int
			temporary        int
			queued           string
			summary          string
			cutoff           uint64
			instructions     string
			instructionsBase string
			instructionsText string
			skillsBase       string
			skillsText       string
			mode             string
			titleCustom      int
			nativeWindow     string
			nativeProvider   string
			nativeModel      string
			activeTools      string
			toolDigests      string
		)
		if err := rows.Scan(&id, &title, &draft, &updated, &provider, &model, &effort, &sessionID, &workspace, &closed, &temporary, &queued, &summary, &cutoff, &instructions, &instructionsBase, &instructionsText, &skillsBase, &skillsText, &mode, &titleCustom, &nativeWindow, &nativeProvider, &nativeModel, &activeTools, &toolDigests); err != nil {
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
			InstructionsBase:   instructionsBase,
			InstructionsText:   instructionsText,
			SkillsBase:         skillsBase,
			SkillsText:         skillsText,
			Mode:               mode,
			TitleCustom:        titleCustom != 0,
			NativeWindow:       nativeWindowItems(nativeWindow),
			NativeProvider:     nativeProvider,
			NativeModel:        nativeModel,
			ActiveTools:        stringList(activeTools),
			ToolDigests:        digestMap(toolDigests),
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
	type rawMessage struct {
		convID uint64
		id     uint64
		role   int
		text   string
		done   int
		errMsg string
		parts  string
		meta   string
	}
	var rawMessages []rawMessage
	for messages.Next() {
		var raw rawMessage
		if err := messages.Scan(&raw.convID, &raw.id, &raw.role, &raw.text, &raw.done, &raw.errMsg, &raw.parts, &raw.meta); err != nil {
			messages.Close()
			return Chats{}, err
		}
		rawMessages = append(rawMessages, raw)
	}
	if err := messages.Err(); err != nil {
		messages.Close()
		return Chats{}, err
	}
	messages.Close()
	blobs := map[string]string{}
	for _, raw := range rawMessages {
		conv := byID[raw.convID]
		if conv == nil {
			continue
		}
		message := &agent.Message{
			ID:    raw.id,
			Role:  agent.Role(raw.role),
			Text:  raw.text,
			Done:  raw.done != 0,
			Err:   raw.errMsg,
			Parts: s.textParts(raw.parts, blobs),
			Meta:  messageMeta(raw.meta),
		}
		message.SyncParts()
		conv.Messages = append(conv.Messages, message)
	}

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

// SaveChats writes every conversation and message, dropping rows the snapshot no longer holds.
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
		if err := saveConversationMeta(tx, conv, pos); err != nil {
			return err
		}
		for mpos, m := range conv.Messages {
			partsJSON, metaJSON, err := encodeMessage(tx, m)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(saveMessageSQL, conv.ID, m.ID, mpos, int(m.Role), m.Text, boolInt(m.Done), m.Err, partsJSON, metaJSON); err != nil {
				return err
			}
		}
	}
	if err := saveSelected(tx, state.Selected); err != nil {
		return err
	}
	return tx.Commit()
}

// SaveChatsMeta writes conversation metadata and the selected chat without rewriting messages.
func (s *Store) SaveChatsMeta(state Chats) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	live := make(map[uint64]bool, len(state.Conversations))
	for _, conv := range state.Conversations {
		live[conv.ID] = true
	}
	if err := deleteGoneConversations(tx, live); err != nil {
		return err
	}
	for pos, conv := range state.Conversations {
		if err := saveConversationMeta(tx, conv, pos); err != nil {
			return err
		}
	}
	if err := saveSelected(tx, state.Selected); err != nil {
		return err
	}
	return tx.Commit()
}

// saveConversationMeta upserts one conversation's columns.
func saveConversationMeta(tx *sql.Tx, conv *agent.Conversation, pos int) error {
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
	activeTools, err := json.Marshal(conv.ActiveTools)
	if err != nil {
		return err
	}
	toolDigests, err := json.Marshal(conv.ToolDigests)
	if err != nil {
		return err
	}
	_, err = tx.Exec(
		`INSERT INTO conversations
		(id, position, title, draft, updated_at, model_provider, model_id, reasoning_effort, session_id, workspace, closed, temporary, queued_json, summary, summary_cutoff, instructions_json, instructions_base, instructions_text, skills_base, skills_text, mode, title_custom, native_window, native_provider, native_model, active_tools_json, tool_digests_json)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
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
			instructions_json = excluded.instructions_json,
			instructions_base = excluded.instructions_base,
			instructions_text = excluded.instructions_text,
			skills_base = excluded.skills_base,
			skills_text = excluded.skills_text,
			mode = excluded.mode,
			title_custom = excluded.title_custom,
			native_window = excluded.native_window,
			native_provider = excluded.native_provider,
			native_model = excluded.native_model,
			active_tools_json = excluded.active_tools_json,
			tool_digests_json = excluded.tool_digests_json`,
		conv.ID, pos, conv.Title, conv.Draft, unixNano(conv.UpdatedAt),
		conv.ModelProvider, conv.ModelID, conv.ReasoningEffort, sessionID, conv.Workspace, boolInt(conv.Closed), boolInt(conv.Temporary),
		string(queued), conv.Summary, conv.SummaryCutoff, string(instructions),
		conv.InstructionsBase, conv.InstructionsText, conv.SkillsBase, conv.SkillsText,
		conv.Mode, boolInt(conv.TitleCustom), nativeWindowText(conv.NativeWindow), conv.NativeProvider, conv.NativeModel,
		string(activeTools), string(toolDigests),
	)
	return err
}

// nativeWindowText encodes a compaction window for storage, empty when there is none.
func nativeWindowText(window []json.RawMessage) string {
	if len(window) == 0 {
		return ""
	}
	data, err := json.Marshal(window)
	if err != nil {
		return ""
	}
	return string(data)
}

// nativeWindowItems decodes a stored compaction window.
func nativeWindowItems(text string) []json.RawMessage {
	if text == "" {
		return nil
	}
	var window []json.RawMessage
	if err := json.Unmarshal([]byte(text), &window); err != nil {
		return nil
	}
	return window
}

// saveSelected remembers the selected conversation id.
func saveSelected(tx *sql.Tx, selected uint64) error {
	_, err := tx.Exec(
		"INSERT INTO app_state (key, value) VALUES ('selected', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		strconv.FormatUint(selected, 10),
	)
	return err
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

// SaveQueued writes one conversation's queued prompts without touching its messages.
func (s *Store) SaveQueued(conversationID uint64, queued []string) error {
	data, err := json.Marshal(queued)
	if err != nil {
		return err
	}
	_, err = s.db.Exec("UPDATE conversations SET queued_json = ? WHERE id = ?", string(data), conversationID)
	return err
}

// SaveMessage writes one message at a streaming boundary, leaving the rest of the conversation untouched, so a crash keeps the parts that finished.
func (s *Store) SaveMessage(conversationID uint64, position int, m *agent.Message) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := saveMessageTx(tx, conversationID, position, m); err != nil {
		return err
	}
	return tx.Commit()
}

// saveMessageTx writes one message snapshot in tx.
func saveMessageTx(tx *sql.Tx, conversationID uint64, position int, m *agent.Message) error {
	partsJSON, metaJSON, err := encodeMessage(tx, m)
	if err != nil {
		return err
	}
	_, err = tx.Exec(saveMessageSQL, conversationID, m.ID, position, int(m.Role), m.Text, boolInt(m.Done), m.Err, partsJSON, metaJSON)
	return err
}

// ReplaceMessages writes a conversation's messages and drops rows it no longer holds.
func (s *Store) ReplaceMessages(conversationID uint64, messages []*agent.Message) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	keep := make(map[uint64]bool, len(messages))
	for pos, m := range messages {
		partsJSON, metaJSON, err := encodeMessage(tx, m)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(saveMessageSQL, conversationID, m.ID, pos, int(m.Role), m.Text, boolInt(m.Done), m.Err, partsJSON, metaJSON); err != nil {
			return err
		}
		keep[m.ID] = true
	}
	rows, err := tx.Query("SELECT id FROM messages WHERE conversation_id = ?", conversationID)
	if err != nil {
		return err
	}
	var stale []uint64
	for rows.Next() {
		var id uint64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		if !keep[id] {
			stale = append(stale, id)
		}
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range stale {
		if _, err := tx.Exec("DELETE FROM messages WHERE conversation_id = ? AND id = ?", conversationID, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteMessagesFrom removes a conversation's messages with id at or above firstID.
func (s *Store) DeleteMessagesFrom(conversationID, firstID uint64) error {
	_, err := s.db.Exec("DELETE FROM messages WHERE conversation_id = ? AND id >= ?", conversationID, firstID)
	return err
}

// deleteGone removes the conversations and messages a snapshot save no longer holds.
func deleteGone(tx *sql.Tx, live map[uint64]*agent.Conversation) error {
	liveIDs := make(map[uint64]bool, len(live))
	for id := range live {
		liveIDs[id] = true
	}
	if err := deleteGoneConversations(tx, liveIDs); err != nil {
		return err
	}
	liveMessages := make(map[uint64]map[uint64]bool, len(live))
	for id, conv := range live {
		ids := make(map[uint64]bool, len(conv.Messages))
		for _, m := range conv.Messages {
			ids[m.ID] = true
		}
		liveMessages[id] = ids
	}
	rows, err := tx.Query("SELECT conversation_id, id FROM messages")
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
		if live[k.conv] == nil || !liveMessages[k.conv][k.message] {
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

// deleteGoneConversations removes conversations missing from live, cascading their rows.
func deleteGoneConversations(tx *sql.Tx, live map[uint64]bool) error {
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
		if !live[id] {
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
	return nil
}

// SaveDraftText writes a conversation's composer text, promoting a first draft to a temporary conversation.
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
