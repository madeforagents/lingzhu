// Package credentials keeps the app's API keys in the system's credential store. Everything else lives in the SQLite store.
package credentials

import (
	"errors"

	"github.com/egoist/mygo"
)

// KeyName is the credential store name for a provider's API key.
func KeyName(providerID string) string {
	return "provider." + providerID + ".api-key"
}

// LoadKey reads a provider's API key.
func LoadKey(providerID string) (string, error) {
	data, err := mygo.Secrets.Get(KeyName(providerID))
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// SaveKey writes a provider's API key.
func SaveKey(providerID, key string) error {
	return mygo.Secrets.Set(KeyName(providerID), []byte(key))
}

// DeleteKey removes a provider's API key.
func DeleteKey(providerID string) error {
	return mygo.Secrets.Delete(KeyName(providerID))
}
