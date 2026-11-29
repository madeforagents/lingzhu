// Package settings holds the app's model settings, kept in the SQLite store,
// and its API key in the system's credential store.
package settings

import (
	"errors"

	"github.com/egoist/mygo"
)

// Settings is what the app remembers about the model service.
type Settings struct {
	BaseURL string
	Model   string
}

const keyName = "api-key"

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
