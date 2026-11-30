package store

// schema is the tables the app creates. Columns marked as left from earlier
// versions are no longer read or written and are dropped with the next
// schema change.
var schema = []string{
	`CREATE TABLE IF NOT EXISTS conversations (
		id INTEGER PRIMARY KEY,
		position INTEGER NOT NULL,
		title TEXT NOT NULL DEFAULT '',
		draft TEXT NOT NULL DEFAULT '',
		updated_at INTEGER NOT NULL DEFAULT 0,
		model_provider TEXT NOT NULL DEFAULT '',
		model_id TEXT NOT NULL DEFAULT '',
		reasoning_effort TEXT NOT NULL DEFAULT '',
		session_id TEXT NOT NULL DEFAULT '',
		workspace TEXT NOT NULL DEFAULT '',
		closed INTEGER NOT NULL DEFAULT 0,
		temporary INTEGER NOT NULL DEFAULT 0,
		queued_json TEXT NOT NULL DEFAULT '[]',
		summary TEXT NOT NULL DEFAULT '',
		summary_cutoff INTEGER NOT NULL DEFAULT 0,
		instructions_json TEXT NOT NULL DEFAULT ''
	)`,
	`CREATE TABLE IF NOT EXISTS messages (
		conversation_id INTEGER NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
		id INTEGER NOT NULL,
		position INTEGER NOT NULL,
		role INTEGER NOT NULL,
		text TEXT NOT NULL DEFAULT '',
		done INTEGER NOT NULL DEFAULT 0,
		err_text TEXT NOT NULL DEFAULT '',
		parts_json TEXT NOT NULL DEFAULT '[]',
		-- status and usage_json are left from earlier versions and are no
		-- longer read or written; drop them with the next schema change.
		status TEXT NOT NULL DEFAULT '',
		usage_json TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (conversation_id, id)
	)`,
	`CREATE INDEX IF NOT EXISTS messages_order ON messages(conversation_id, position)`,
	`CREATE TABLE IF NOT EXISTS provider_configs (
		id TEXT PRIMARY KEY,
		preset TEXT NOT NULL,
		name TEXT NOT NULL,
		base_url TEXT NOT NULL,
		chat_path TEXT NOT NULL DEFAULT '',
		models_path TEXT NOT NULL DEFAULT '',
		key_required INTEGER NOT NULL DEFAULT 0,
		models_json TEXT NOT NULL DEFAULT '[]',
		-- enabled and updated_at are left from earlier versions and are no
		-- longer read or written; drop them with the next schema change.
		enabled INTEGER NOT NULL DEFAULT 1,
		created_at INTEGER NOT NULL DEFAULT 0,
		updated_at INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS app_state (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS permission_rules (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		action TEXT NOT NULL,
		resource TEXT NOT NULL,
		created_at INTEGER NOT NULL DEFAULT 0,
		UNIQUE(action, resource)
	)`,
}
