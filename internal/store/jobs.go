package store

import (
	"lingzhu/internal/job"
)

// saveJobSQL writes a background command, replacing the row a start saved.
const saveJobSQL = `INSERT INTO shell_jobs
	(id, conversation_id, command, workdir, output_path, pid, status, exit_code, error_text, started_at, completed_at, notified)
	VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(id) DO UPDATE SET
		conversation_id = excluded.conversation_id,
		command = excluded.command,
		workdir = excluded.workdir,
		output_path = excluded.output_path,
		pid = excluded.pid,
		status = excluded.status,
		exit_code = excluded.exit_code,
		error_text = excluded.error_text,
		started_at = excluded.started_at,
		completed_at = excluded.completed_at,
		notified = excluded.notified`

// SaveJob writes a background command.
func (s *Store) SaveJob(record job.Record) error {
	_, err := s.db.Exec(saveJobSQL,
		record.ID, record.ConversationID, record.Command, record.Workdir, record.OutputPath,
		record.PID, string(record.Status), record.ExitCode, record.Error,
		record.StartedAt, record.CompletedAt, boolInt(record.Notified),
	)
	return err
}

// FinishJob writes a background command's final state.
func (s *Store) FinishJob(record job.Record) error {
	return s.SaveJob(record)
}

// LoadJobs reads every stored background command in the order it started.
func (s *Store) LoadJobs() ([]job.Record, error) {
	rows, err := s.db.Query(`SELECT id, conversation_id, command, workdir, output_path, pid,
		status, exit_code, error_text, started_at, completed_at, notified
		FROM shell_jobs ORDER BY started_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var records []job.Record
	for rows.Next() {
		var (
			record   job.Record
			status   string
			notified int
		)
		if err := rows.Scan(
			&record.ID, &record.ConversationID, &record.Command, &record.Workdir, &record.OutputPath,
			&record.PID, &status, &record.ExitCode, &record.Error,
			&record.StartedAt, &record.CompletedAt, &notified,
		); err != nil {
			return nil, err
		}
		record.Status = job.Status(status)
		record.Notified = notified != 0
		records = append(records, record)
	}
	return records, rows.Err()
}
