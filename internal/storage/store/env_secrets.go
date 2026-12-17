package store

import "encoding/json"

const envSecretsStateKey = "env_secrets"

// EnvSecret is the metadata of one environment secret; its value lives in the credential store.
type EnvSecret struct {
	Name      string `json:"name"`
	Scope     string `json:"scope"`
	Project   string `json:"project,omitempty"`
	UpdatedAt int64  `json:"updated_at,omitempty"`
}

// LoadEnvSecrets reads stored environment secret metadata.
func (s *Store) LoadEnvSecrets() ([]EnvSecret, error) {
	value, ok, err := s.LoadState(envSecretsStateKey)
	if err != nil || !ok || value == "" {
		return nil, err
	}
	var out []EnvSecret
	if err := json.Unmarshal([]byte(value), &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SaveEnvSecrets writes environment secret metadata, never values.
func (s *Store) SaveEnvSecrets(list []EnvSecret) error {
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return s.SaveState(envSecretsStateKey, string(data))
}
