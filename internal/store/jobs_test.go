package store

import (
	"testing"

	"lingzhu/internal/job"
)

// Background commands survive a database round trip and keep their final state.
func TestJobRoundTrip(t *testing.T) {
	s, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	record := job.Record{
		ID:             "job_1",
		ConversationID: 7,
		Command:        "go test ./...",
		Workdir:        "C:/work",
		OutputPath:     "C:/output/shell.log",
		PID:            123,
		Status:         job.Running,
		StartedAt:      10,
	}
	if err := s.SaveJob(record); err != nil {
		t.Fatal(err)
	}
	records, err := s.LoadJobs()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Command != record.Command || records[0].Status != job.Running {
		t.Fatalf("loaded %+v", records)
	}
	record.Status = job.Done
	record.ExitCode = 0
	record.CompletedAt = 20
	record.Notified = true
	if err := s.FinishJob(record); err != nil {
		t.Fatal(err)
	}
	records, err = s.LoadJobs()
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 || records[0].Status != job.Done || !records[0].Notified || records[0].CompletedAt != 20 {
		t.Errorf("finished %+v", records)
	}
}
