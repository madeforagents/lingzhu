// Package secrets stores environment secret metadata and resolves values for prompts and redaction.
package secrets

import (
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"lingzhu/internal/storage/store"
	"lingzhu/internal/workspace/tool"
)

// Vault stores secret values outside the database.
type Vault interface {
	Load(scope, project, name string) (string, error)
	Save(scope, project, name, value string) error
	Delete(scope, project, name string) error
}

type snapshot struct {
	values   map[string]string
	redactor *tool.SecretRedactor
}

// Manager holds environment secret metadata and caches resolved values.
type Manager struct {
	mu        sync.Mutex
	vault     Vault
	persist   func([]store.EnvSecret) error
	metas     []store.EnvSecret
	retired   map[string][]tool.SecretValue
	snapshots map[string]snapshot
}

// New makes a manager with a vault and a metadata persistence callback.
func New(vault Vault, persist func([]store.EnvSecret) error) *Manager {
	return &Manager{vault: vault, persist: persist}
}

// SetVault replaces the value storage and drops cached resolved values.
func (m *Manager) SetVault(vault Vault) {
	m.mu.Lock()
	m.vault = vault
	m.snapshots = map[string]snapshot{}
	m.mu.Unlock()
}

// Load replaces stored metadata and drops cached resolved values.
func (m *Manager) Load(metas []store.EnvSecret) {
	m.mu.Lock()
	m.metas = append([]store.EnvSecret(nil), metas...)
	m.snapshots = map[string]snapshot{}
	m.mu.Unlock()
}

// ProjectKey normalizes a workspace path so project secrets follow it.
func ProjectKey(workspace string) string {
	if strings.TrimSpace(workspace) == "" {
		return ""
	}
	if abs, err := filepath.Abs(workspace); err == nil {
		workspace = abs
	}
	if resolved, err := filepath.EvalSymlinks(workspace); err == nil {
		workspace = resolved
	}
	workspace = filepath.Clean(workspace)
	if runtime.GOOS == "windows" {
		workspace = strings.ToLower(workspace)
	}
	return workspace
}

// Prompt lists effective secret names and scopes for the system prompt, never values.
func (m *Manager) Prompt(workspace string) string {
	project := ProjectKey(workspace)
	m.mu.Lock()
	metas := m.effectiveMetasLocked(project)
	m.mu.Unlock()
	lines := make([]string, 0, len(metas))
	for _, meta := range metas {
		lines = append(lines, fmt.Sprintf("- %s (%s)", meta.Name, meta.Scope))
	}
	return strings.Join(lines, "\n")
}

// Values returns the effective secret values injected into shell commands.
func (m *Manager) Values(workspace string) map[string]string {
	project := ProjectKey(workspace)
	m.mu.Lock()
	snap := m.snapshotLocked(project, false)
	m.mu.Unlock()
	values := make(map[string]string, len(snap.values))
	maps.Copy(values, snap.values)
	return values
}

// Redact scrubs secret values configured for a workspace from text.
func (m *Manager) Redact(workspace, text string) string {
	project := ProjectKey(workspace)
	m.mu.Lock()
	snap := m.snapshotLocked(project, false)
	m.mu.Unlock()
	return snap.redactor.Text(text)
}

// RedactAll scrubs every stored secret value, for output not tied to one workspace.
func (m *Manager) RedactAll(text string) string {
	m.mu.Lock()
	snap := m.snapshotLocked("*", true)
	m.mu.Unlock()
	return snap.redactor.Text(text)
}

// Find returns a secret's metadata and stored value when it is actually stored.
func (m *Manager) Find(project, name string) (store.EnvSecret, string, bool) {
	m.mu.Lock()
	meta, ok := m.findMetaLocked(project, name)
	vault := m.vault
	m.mu.Unlock()
	if !ok || vault == nil {
		return store.EnvSecret{}, "", false
	}
	value, err := vault.Load(meta.Scope, meta.Project, meta.Name)
	if err != nil || value == "" {
		return store.EnvSecret{}, "", false
	}
	return meta, value, true
}

// ValidateValue checks a secret value before it reaches the vault.
func ValidateValue(value string) error {
	if value == "" {
		return errors.New("the secret value cannot be empty")
	}
	if len(value) > 65536 {
		return errors.New("the secret value is too long")
	}
	if strings.ContainsRune(value, 0) {
		return errors.New("the secret value is invalid")
	}
	return nil
}

// Save stores one secret's value in the vault and its metadata in the database.
func (m *Manager) Save(scope, project, name, value string) error {
	if err := ValidateValue(value); err != nil {
		return err
	}
	if scope == "global" {
		project = ""
	} else if scope != "project" || project == "" {
		return errors.New("project scope needs a workspace")
	}
	if m.vault == nil {
		return errors.New("secret storage is unavailable")
	}
	previous, _ := m.vault.Load(scope, project, name)
	if err := m.vault.Save(scope, project, name, value); err != nil {
		return err
	}
	m.mu.Lock()
	if previous != "" && previous != value {
		m.rememberRetiredLocked(scope, project, name, previous)
	}
	list := make([]store.EnvSecret, 0, len(m.metas)+1)
	for _, meta := range m.metas {
		if meta.Name == name && meta.Scope == scope && meta.Project == project {
			continue
		}
		list = append(list, meta)
	}
	list = append(list, store.EnvSecret{
		Name: name, Scope: scope, Project: project, UpdatedAt: time.Now().UnixMilli(),
	})
	slices.SortFunc(list, func(x, y store.EnvSecret) int {
		if c := strings.Compare(x.Name, y.Name); c != 0 {
			return c
		}
		return strings.Compare(x.Scope, y.Scope)
	})
	m.metas = list
	m.snapshots = map[string]snapshot{}
	var persistErr error
	if m.persist != nil {
		persistErr = m.persist(append([]store.EnvSecret(nil), list...))
	}
	m.mu.Unlock()
	return persistErr
}

// Delete removes a stored secret and retires its value for redaction.
func (m *Manager) Delete(scope, project, name string) error {
	if scope == "global" {
		project = ""
	}
	if m.vault == nil {
		return errors.New("secret storage is unavailable")
	}
	previous, _ := m.vault.Load(scope, project, name)
	if err := m.vault.Delete(scope, project, name); err != nil {
		return err
	}
	m.mu.Lock()
	if previous != "" {
		m.rememberRetiredLocked(scope, project, name, previous)
	}
	list := make([]store.EnvSecret, 0, len(m.metas))
	for _, meta := range m.metas {
		if meta.Name == name && meta.Scope == scope && meta.Project == project {
			continue
		}
		list = append(list, meta)
	}
	m.metas = list
	m.snapshots = map[string]snapshot{}
	var persistErr error
	if m.persist != nil {
		persistErr = m.persist(append([]store.EnvSecret(nil), list...))
	}
	m.mu.Unlock()
	return persistErr
}

func (m *Manager) effectiveMetasLocked(project string) []store.EnvSecret {
	byName := map[string]store.EnvSecret{}
	for _, meta := range m.metas {
		if meta.Scope == "global" && meta.Project == "" {
			byName[meta.Name] = meta
		}
	}
	if project != "" {
		for _, meta := range m.metas {
			if meta.Scope == "project" && meta.Project == project {
				byName[meta.Name] = meta
			}
		}
	}
	out := make([]store.EnvSecret, 0, len(byName))
	for _, meta := range byName {
		out = append(out, meta)
	}
	slices.SortFunc(out, func(x, y store.EnvSecret) int { return strings.Compare(x.Name, y.Name) })
	return out
}

func (m *Manager) findMetaLocked(project, name string) (store.EnvSecret, bool) {
	if project != "" {
		for _, meta := range m.metas {
			if meta.Name == name && meta.Scope == "project" && meta.Project == project {
				return meta, true
			}
		}
	}
	for _, meta := range m.metas {
		if meta.Name == name && meta.Scope == "global" && meta.Project == "" {
			return meta, true
		}
	}
	return store.EnvSecret{}, false
}

func (m *Manager) snapshotLocked(key string, all bool) snapshot {
	if snap, ok := m.snapshots[key]; ok {
		return snap
	}
	values := map[string]string{}
	var retired []tool.SecretValue
	var redactor *tool.SecretRedactor
	if all {
		var entries []tool.SecretValue
		for _, meta := range m.metas {
			if m.vault != nil {
				if value, err := m.vault.Load(meta.Scope, meta.Project, meta.Name); err == nil && value != "" {
					entries = append(entries, tool.SecretValue{Name: meta.Name, Value: value})
				}
			}
		}
		for _, list := range m.retired {
			retired = append(retired, list...)
		}
		redactor = tool.NewSecretRedactorValues(entries, retired)
	} else {
		for _, meta := range m.effectiveMetasLocked(key) {
			if m.vault != nil {
				if value, err := m.vault.Load(meta.Scope, meta.Project, meta.Name); err == nil && value != "" {
					values[meta.Name] = value
				}
			}
		}
		retired = append(retired, m.retired[""]...)
		if key != "" {
			retired = append(retired, m.retired[key]...)
		}
		redactor = tool.NewSecretRedactor(values, retired)
	}
	snap := snapshot{values: values, redactor: redactor}
	if m.snapshots == nil {
		m.snapshots = map[string]snapshot{}
	}
	m.snapshots[key] = snap
	return snap
}

func (m *Manager) rememberRetiredLocked(scope, project, name, value string) {
	key := project
	if scope == "global" {
		key = ""
	}
	if m.retired == nil {
		m.retired = map[string][]tool.SecretValue{}
	}
	for _, existing := range m.retired[key] {
		if existing.Name == name && existing.Value == value {
			return
		}
	}
	m.retired[key] = append(m.retired[key], tool.SecretValue{Name: name, Value: value})
}
