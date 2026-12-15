package store

// schema is the tables the app creates.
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
		instructions_json TEXT NOT NULL DEFAULT '',
		instructions_base TEXT NOT NULL DEFAULT '',
		instructions_text TEXT NOT NULL DEFAULT '',
		skills_base TEXT NOT NULL DEFAULT '',
		skills_text TEXT NOT NULL DEFAULT '',
		mode TEXT NOT NULL DEFAULT '',
		title_custom INTEGER NOT NULL DEFAULT 0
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
		meta_json TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (conversation_id, id)
	)`,
	`CREATE INDEX IF NOT EXISTS messages_order ON messages(conversation_id, position)`,
	`CREATE TABLE IF NOT EXISTS llm_steps (
		conversation_id INTEGER NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
		id TEXT NOT NULL,
		message_id INTEGER NOT NULL DEFAULT 0,
		kind TEXT NOT NULL DEFAULT 'chat',
		provider TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL DEFAULT '',
		reasoning_effort TEXT NOT NULL DEFAULT '',
		response_id TEXT NOT NULL DEFAULT '',
		response_model TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL DEFAULT 'running',
		started_at INTEGER NOT NULL DEFAULT 0,
		first_token_at INTEGER NOT NULL DEFAULT 0,
		completed_at INTEGER NOT NULL DEFAULT 0,
		finish TEXT NOT NULL DEFAULT '',
		raw_finish TEXT NOT NULL DEFAULT '',
		input_tokens INTEGER NOT NULL DEFAULT 0,
		output_tokens INTEGER NOT NULL DEFAULT 0,
		reasoning_tokens INTEGER NOT NULL DEFAULT 0,
		cache_read INTEGER NOT NULL DEFAULT 0,
		cache_write INTEGER NOT NULL DEFAULT 0,
		cost REAL NOT NULL DEFAULT 0,
		error_json TEXT NOT NULL DEFAULT '',
		PRIMARY KEY (conversation_id, id)
	)`,
	`CREATE INDEX IF NOT EXISTS llm_steps_order ON llm_steps(conversation_id, started_at, id)`,
	`CREATE TABLE IF NOT EXISTS shell_jobs (
		id TEXT PRIMARY KEY,
		conversation_id INTEGER NOT NULL DEFAULT 0,
		command TEXT NOT NULL DEFAULT '',
		workdir TEXT NOT NULL DEFAULT '',
		output_id TEXT NOT NULL DEFAULT '',
		pid INTEGER NOT NULL DEFAULT 0,
		status TEXT NOT NULL DEFAULT 'running',
		exit_code INTEGER NOT NULL DEFAULT 0,
		error_text TEXT NOT NULL DEFAULT '',
		started_at INTEGER NOT NULL DEFAULT 0,
		completed_at INTEGER NOT NULL DEFAULT 0,
		notified INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS shell_jobs_order ON shell_jobs(started_at, id)`,
	`CREATE INDEX IF NOT EXISTS shell_jobs_conversation ON shell_jobs(conversation_id, started_at)`,
	`CREATE TABLE IF NOT EXISTS provider_configs (
		id TEXT PRIMARY KEY,
		preset TEXT NOT NULL,
		name TEXT NOT NULL,
		base_url TEXT NOT NULL,
		chat_path TEXT NOT NULL DEFAULT '',
		models_path TEXT NOT NULL DEFAULT '',
		key_required INTEGER NOT NULL DEFAULT 0,
		models_json TEXT NOT NULL DEFAULT '[]',
		created_at INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE TABLE IF NOT EXISTS app_state (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL
	)`,
	`CREATE TABLE IF NOT EXISTS outputs (
		id TEXT PRIMARY KEY,
		created_at INTEGER NOT NULL DEFAULT 0,
		body TEXT NOT NULL
	)`,
	`CREATE INDEX IF NOT EXISTS outputs_age ON outputs(created_at)`,
	`CREATE TABLE IF NOT EXISTS file_backups (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		conversation_id INTEGER NOT NULL REFERENCES conversations(id) ON DELETE CASCADE,
		tool_call_id TEXT NOT NULL,
		path TEXT NOT NULL,
		existed INTEGER NOT NULL DEFAULT 1,
		body TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS file_backups_conversation ON file_backups(conversation_id, id)`,
	`CREATE TABLE IF NOT EXISTS permission_rules (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		action TEXT NOT NULL,
		resource TEXT NOT NULL,
		created_at INTEGER NOT NULL DEFAULT 0,
		UNIQUE(action, resource)
	)`,
	`CREATE TABLE IF NOT EXISTS blobs (
		id TEXT PRIMARY KEY,
		mime TEXT NOT NULL DEFAULT '',
		data BLOB NOT NULL,
		created_at INTEGER NOT NULL DEFAULT 0
	)`,
	`CREATE INDEX IF NOT EXISTS blobs_age ON blobs(created_at)`,
}
