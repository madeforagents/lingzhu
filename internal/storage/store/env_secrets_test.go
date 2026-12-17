package store

import (
	"reflect"
	"testing"
)

// Environment secret metadata survives a reopened database.
func TestEnvSecretsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []EnvSecret{
		{Name: "API_KEY", Scope: "project", Project: "c:/work", UpdatedAt: 10},
		{Name: "TOKEN", Scope: "global", UpdatedAt: 20},
	}
	if err := s.SaveEnvSecrets(want); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	got, err := s.LoadEnvSecrets()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("env secrets %+v, want %+v", got, want)
	}
}
