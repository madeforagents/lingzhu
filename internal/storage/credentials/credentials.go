// Package credentials keeps the app's API keys in the system's credential store. Everything else lives in the SQLite store.
package credentials

import (
	"crypto/sha256"
	"encoding/hex"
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

// LoadEnv reads one MCP server's env values.
func LoadEnv(server string) ([]byte, error) {
	data, err := mygo.Secrets.Get(EnvKeyName(server))
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, nil
	}
	return data, err
}

// SaveEnv writes one MCP server's env values.
func SaveEnv(server string, data []byte) error {
	return mygo.Secrets.Set(EnvKeyName(server), data)
}

// DeleteEnv removes one MCP server's env values.
func DeleteEnv(server string) error {
	return mygo.Secrets.Delete(EnvKeyName(server))
}

// EnvKeyName is the credential store name for an MCP server's environment map.
func EnvKeyName(server string) string {
	return "mcp." + server + ".env"
}

// DeleteKey removes a provider's API key.
func DeleteKey(providerID string) error {
	return mygo.Secrets.Delete(KeyName(providerID))
}

// LoadHeaders reads one MCP server's HTTP header values.
func LoadHeaders(server string) ([]byte, error) {
	data, err := mygo.Secrets.Get(HeadersKeyName(server))
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return nil, nil
	}
	return data, err
}

// SaveHeaders writes one MCP server's HTTP header values.
func SaveHeaders(server string, data []byte) error {
	return mygo.Secrets.Set(HeadersKeyName(server), data)
}

// DeleteHeaders removes one MCP server's HTTP header values.
func DeleteHeaders(server string) error {
	return mygo.Secrets.Delete(HeadersKeyName(server))
}

// HeadersKeyName is the credential store name for an MCP server's header map.
func HeadersKeyName(server string) string {
	return "mcp." + server + ".headers"
}

// EnvSecretKeyName is the credential store name for an environment secret.
func EnvSecretKeyName(scope, project, name string) string {
	sum := sha256.Sum256([]byte(scope + "\x00" + project + "\x00" + name))
	return "env-secret." + hex.EncodeToString(sum[:16])
}

// LoadEnvSecret reads one environment secret; missing secrets come back empty.
func LoadEnvSecret(scope, project, name string) (string, error) {
	data, err := mygo.Secrets.Get(EnvSecretKeyName(scope, project, name))
	if errors.Is(err, mygo.ErrSecretNotFound) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// SaveEnvSecret writes one environment secret.
func SaveEnvSecret(scope, project, name, value string) error {
	return mygo.Secrets.Set(EnvSecretKeyName(scope, project, name), []byte(value))
}

// DeleteEnvSecret removes one environment secret.
func DeleteEnvSecret(scope, project, name string) error {
	return mygo.Secrets.Delete(EnvSecretKeyName(scope, project, name))
}
