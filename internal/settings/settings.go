// Package settings keeps the app's model settings on disk and its API key
// in the system's credential store.
package settings

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
)

// Settings is what the app remembers about the model service.
type Settings struct {
	BaseURL string `json:"base_url"`
	Model   string `json:"model"`
}

const (
	fileName = "settings.json"
	keyName  = "api-key"
)

// Load reads the settings in dir. A missing file is zero settings.
func Load(dir string) (Settings, error) {
	var s Settings
	if dir == "" {
		return s, nil
	}
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return Settings{}, err
	}
	if err := json.Unmarshal(data, &s); err != nil {
		return Settings{}, err
	}
	return s, nil
}

// Save writes the settings in dir.
func Save(dir string, s Settings) error {
	if dir == "" {
		return errors.New("没有应用数据目录")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(dir, fileName), data, 0o600)
}

// LoadKey reads the API key from the credential store.
func LoadKey() (string, error) {
	data, err := mygo.Secrets.Get(keyName)
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// SaveKey writes the API key to the credential store.
func SaveKey(key string) error {
	return mygo.Secrets.Set(keyName, []byte(key))
}

// DeleteKey removes the API key from the credential store.
func DeleteKey() error {
	return mygo.Secrets.Delete(keyName)
}
