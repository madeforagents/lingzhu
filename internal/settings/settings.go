// Package settings keeps the app's API keys in the system's credential
// store. Everything else lives in the SQLite store.
package settings

import (
	"errors"

	"github.com/egoist/mygo"
)

// legacyKeyName is the key earlier versions stored a single custom
// provider's key under. Keeping it makes an upgrade silent.
const legacyKeyName = "api-key"

// KeyName is the credential store name for a provider's API key.
func KeyName(providerID string) string {
	if providerID == "custom" {
		return legacyKeyName
	}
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
