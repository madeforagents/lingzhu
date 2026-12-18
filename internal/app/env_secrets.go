package app

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/storage/credentials"
	"lingzhu/internal/storage/store"
	"lingzhu/internal/workspace/job"
	"lingzhu/internal/workspace/tool"
)

// envSecretVault stores environment secret values outside the database; tests replace it.
type envSecretVault interface {
	Load(scope, project, name string) (string, error)
	Save(scope, project, name, value string) error
	Delete(scope, project, name string) error
}

type credentialEnvVault struct{}

func (credentialEnvVault) Load(scope, project, name string) (string, error) {
	return credentials.LoadEnvSecret(scope, project, name)
}

func (credentialEnvVault) Save(scope, project, name, value string) error {
	return credentials.SaveEnvSecret(scope, project, name, value)
}

func (credentialEnvVault) Delete(scope, project, name string) error {
	return credentials.DeleteEnvSecret(scope, project, name)
}

type envSecretSnapshot struct {
	Values   map[string]string
	Redactor *tool.SecretRedactor
}

// secretProjectKey normalizes a workspace path so project secrets follow it.
func secretProjectKey(workspace string) string {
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

// loadEnvSecrets reads stored environment secret metadata.
func (a *App) loadEnvSecrets() {
	if a.store == nil {
		return
	}
	list, err := a.store.LoadEnvSecrets()
	if err != nil {
		a.loadErr = a.text.ErrLoadSettings() + err.Error()
		return
	}
	a.secretsMu.Lock()
	a.envSecrets = append([]store.EnvSecret(nil), list...)
	a.secretSnapshots = map[string]envSecretSnapshot{}
	a.secretsMu.Unlock()
}

// envSecretPrompt lists effective secret names and scopes for the system prompt, never values.
func (a *App) envSecretPrompt(workspace string) string {
	project := secretProjectKey(workspace)
	a.secretsMu.Lock()
	metas := a.effectiveEnvSecretMetasLocked(project)
	a.secretsMu.Unlock()
	lines := make([]string, 0, len(metas))
	for _, meta := range metas {
		lines = append(lines, fmt.Sprintf("- %s (%s)", meta.Name, meta.Scope))
	}
	return strings.Join(lines, "\n")
}

// envSecretValues returns the effective secret values injected into shell commands.
func (a *App) envSecretValues(workspace string) map[string]string {
	project := secretProjectKey(workspace)
	a.secretsMu.Lock()
	snapshot := a.secretSnapshotLocked(project, false)
	a.secretsMu.Unlock()
	values := make(map[string]string, len(snapshot.Values))
	maps.Copy(values, snapshot.Values)
	return values
}

// redactEnvSecrets scrubs secret values configured for a workspace from text.
func (a *App) redactEnvSecrets(workspace, text string) string {
	project := secretProjectKey(workspace)
	a.secretsMu.Lock()
	snapshot := a.secretSnapshotLocked(project, false)
	a.secretsMu.Unlock()
	return snapshot.Redactor.Text(text)
}

// redactAllEnvSecrets scrubs every stored secret value, for output not tied to one workspace.
func (a *App) redactAllEnvSecrets(text string) string {
	a.secretsMu.Lock()
	snapshot := a.secretSnapshotLocked("*", true)
	a.secretsMu.Unlock()
	return snapshot.Redactor.Text(text)
}

// effectiveEnvSecretMetasLocked resolves project secrets over global ones by name.
func (a *App) effectiveEnvSecretMetasLocked(project string) []store.EnvSecret {
	byName := map[string]store.EnvSecret{}
	for _, meta := range a.envSecrets {
		if meta.Scope == "global" && meta.Project == "" {
			byName[meta.Name] = meta
		}
	}
	if project != "" {
		for _, meta := range a.envSecrets {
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

// findEnvSecretMetaLocked finds a secret's metadata, preferring project scope.
func (a *App) findEnvSecretMetaLocked(project, name string) (store.EnvSecret, bool) {
	if project != "" {
		for _, meta := range a.envSecrets {
			if meta.Name == name && meta.Scope == "project" && meta.Project == project {
				return meta, true
			}
		}
	}
	for _, meta := range a.envSecrets {
		if meta.Name == name && meta.Scope == "global" && meta.Project == "" {
			return meta, true
		}
	}
	return store.EnvSecret{}, false
}

// findEffectiveEnvSecret finds a secret's metadata and value when it is actually stored.
func (a *App) findEffectiveEnvSecret(project, name string) (store.EnvSecret, string, bool) {
	a.secretsMu.Lock()
	meta, ok := a.findEnvSecretMetaLocked(project, name)
	vault := a.envVault
	a.secretsMu.Unlock()
	if !ok || vault == nil {
		return store.EnvSecret{}, "", false
	}
	value, err := vault.Load(meta.Scope, meta.Project, meta.Name)
	if err != nil || value == "" {
		return store.EnvSecret{}, "", false
	}
	return meta, value, true
}

// secretSnapshotLocked caches effective values and their redactor for a project or all projects.
func (a *App) secretSnapshotLocked(key string, all bool) envSecretSnapshot {
	if snapshot, ok := a.secretSnapshots[key]; ok {
		return snapshot
	}
	values := map[string]string{}
	var retired []tool.SecretValue
	var redactor *tool.SecretRedactor
	if all {
		var entries []tool.SecretValue
		for _, meta := range a.envSecrets {
			if a.envVault != nil {
				if value, err := a.envVault.Load(meta.Scope, meta.Project, meta.Name); err == nil && value != "" {
					entries = append(entries, tool.SecretValue{Name: meta.Name, Value: value})
				}
			}
		}
		for _, list := range a.retiredSecrets {
			retired = append(retired, list...)
		}
		redactor = tool.NewSecretRedactorValues(entries, retired)
	} else {
		for _, meta := range a.effectiveEnvSecretMetasLocked(key) {
			if a.envVault != nil {
				if value, err := a.envVault.Load(meta.Scope, meta.Project, meta.Name); err == nil && value != "" {
					values[meta.Name] = value
				}
			}
		}
		retired = append(retired, a.retiredSecrets[""]...)
		if key != "" {
			retired = append(retired, a.retiredSecrets[key]...)
		}
		redactor = tool.NewSecretRedactor(values, retired)
	}
	snapshot := envSecretSnapshot{Values: values, Redactor: redactor}
	if a.secretSnapshots == nil {
		a.secretSnapshots = map[string]envSecretSnapshot{}
	}
	a.secretSnapshots[key] = snapshot
	return snapshot
}

// rememberRetiredSecretLocked keeps a replaced value so older output stays scrubbed.
func (a *App) rememberRetiredSecretLocked(scope, project, name, value string) {
	key := project
	if scope == "global" {
		key = ""
	}
	if a.retiredSecrets == nil {
		a.retiredSecrets = map[string][]tool.SecretValue{}
	}
	for _, existing := range a.retiredSecrets[key] {
		if existing.Name == name && existing.Value == value {
			return
		}
	}
	a.retiredSecrets[key] = append(a.retiredSecrets[key], tool.SecretValue{Name: name, Value: value})
}

// saveEnvSecret stores one secret's value in the vault and its metadata in the database.
func (a *App) saveEnvSecret(scope, project, name, value string) error {
	if err := validateSecretValue(value); err != nil {
		return err
	}
	if scope == "global" {
		project = ""
	} else if scope != "project" || project == "" {
		return errors.New("project scope needs a workspace")
	}
	if a.envVault == nil {
		return errors.New("secret storage is unavailable")
	}
	previous, _ := a.envVault.Load(scope, project, name)
	if err := a.envVault.Save(scope, project, name, value); err != nil {
		return err
	}
	a.secretsMu.Lock()
	if previous != "" && previous != value {
		a.rememberRetiredSecretLocked(scope, project, name, previous)
	}
	list := make([]store.EnvSecret, 0, len(a.envSecrets)+1)
	for _, meta := range a.envSecrets {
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
	a.envSecrets = list
	a.secretSnapshots = map[string]envSecretSnapshot{}
	var persistErr error
	if a.store != nil {
		persistErr = a.store.SaveEnvSecrets(append([]store.EnvSecret(nil), list...))
	}
	a.secretsMu.Unlock()
	return persistErr
}

// deleteEnvSecret removes a stored secret and retires its value for redaction.
func (a *App) deleteEnvSecret(scope, project, name string) error {
	if scope == "global" {
		project = ""
	}
	if a.envVault == nil {
		return errors.New("secret storage is unavailable")
	}
	previous, _ := a.envVault.Load(scope, project, name)
	if err := a.envVault.Delete(scope, project, name); err != nil {
		return err
	}
	a.secretsMu.Lock()
	if previous != "" {
		a.rememberRetiredSecretLocked(scope, project, name, previous)
	}
	list := make([]store.EnvSecret, 0, len(a.envSecrets))
	for _, meta := range a.envSecrets {
		if meta.Name == name && meta.Scope == scope && meta.Project == project {
			continue
		}
		list = append(list, meta)
	}
	a.envSecrets = list
	a.secretSnapshots = map[string]envSecretSnapshot{}
	var persistErr error
	if a.store != nil {
		persistErr = a.store.SaveEnvSecrets(append([]store.EnvSecret(nil), list...))
	}
	a.secretsMu.Unlock()
	return persistErr
}

// validateSecretValue checks a secret value before it reaches the vault.
func validateSecretValue(value string) error {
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

// requestSecret returns an existing secret's status or waits for the user to provide a new one.
func (a *App) requestSecret(ctx context.Context, convID uint64, workspace string, req tool.SecretRequest) (tool.SecretResult, error) {
	project := secretProjectKey(workspace)
	if meta, _, ok := a.findEffectiveEnvSecret(project, req.Name); ok {
		return tool.SecretResult{Name: meta.Name, Scope: meta.Scope, Status: tool.SecretStatusAlreadySet}, nil
	}
	if a.secretAnswer != nil {
		return a.secretAnswer(req)
	}
	prompt := newSecretPrompt(req, project)
	prompt.convID = convID
	if !a.enqueueSecret(prompt) {
		return tool.SecretResult{}, errors.New("no window for a secret request")
	}
	select {
	case result := <-prompt.reply:
		return result.result, result.err
	case <-ctx.Done():
		a.removeSecret(prompt)
		return tool.SecretResult{}, ctx.Err()
	}
}

type secretPrompt struct {
	convID     uint64
	projectKey string
	name       string
	reason     string
	scope      string
	err        string
	reply      chan secretResult
}

type secretResult struct {
	result tool.SecretResult
	err    error
}

func newSecretPrompt(req tool.SecretRequest, projectKey string) *secretPrompt {
	scope := req.Scope
	if scope != "project" && scope != "global" {
		scope = "project"
	}
	if projectKey == "" {
		scope = "global"
	}
	return &secretPrompt{
		projectKey: projectKey,
		name:       req.Name,
		reason:     req.Reason,
		scope:      scope,
		reply:      make(chan secretResult, 1),
	}
}

func (a *App) enqueueSecret(prompt *secretPrompt) bool {
	if a.Win == nil {
		return false
	}
	a.postEvent(secretEnqueuedEvent{prompt: prompt})
	return true
}

func (a *App) removeSecret(prompt *secretPrompt) {
	a.postEvent(secretRemovedEvent{prompt: prompt})
}

// toggleSecretScope switches the pending prompt between project and global scope.
func (a *App) toggleSecretScope() {
	prompt := a.secret.Current()
	if prompt == nil || prompt.projectKey == "" {
		return
	}
	if prompt.scope == "project" {
		prompt.scope = "global"
	} else {
		prompt.scope = "project"
	}
	prompt.err = ""
	a.touchScopes(scopeSecret)
}

// saveSecret stores the value the user entered for the current prompt.
func (a *App) saveSecret(value string) {
	prompt := a.secret.Current()
	if prompt == nil {
		return
	}
	if err := validateSecretValue(value); err != nil {
		if value == "" {
			prompt.err = a.text.SecretEmptyError()
		} else {
			prompt.err = a.text.SecretInvalidError()
		}
		a.touchScopes(scopeSecret)
		return
	}
	scope := prompt.scope
	if scope == "project" && prompt.projectKey == "" {
		scope = "global"
	}
	if err := a.saveEnvSecret(scope, prompt.projectKey, prompt.name, value); err != nil {
		prompt.err = a.text.SecretSaveFailed() + err.Error()
		a.touchScopes(scopeSecret)
		return
	}
	meta, stored, ok := a.findEffectiveEnvSecret(prompt.projectKey, prompt.name)
	if !ok || stored == "" {
		prompt.err = a.text.SecretSaveFailed() + a.text.SecretNotStored()
		a.touchScopes(scopeSecret)
		return
	}
	a.finishSecret(tool.SecretResult{Name: meta.Name, Scope: meta.Scope, Status: tool.SecretStatusSet}, nil)
}

// finishSecret answers the waiting request_secret call and opens any next prompt.
func (a *App) finishSecret(result tool.SecretResult, err error) {
	prompt := a.secret.Take()
	if prompt == nil {
		return
	}
	prompt.reply <- secretResult{result: result, err: err}
	a.touchScopes(scopeSecret)
}

// dismissSecret tells the waiting request_secret call that the user closed the prompt.
func (a *App) dismissSecret() {
	if a.secret.Current() == nil {
		return
	}
	a.finishSecret(tool.SecretResult{}, agent.ErrDismissed)
}

// jobStore wraps the database so background command output is scrubbed before it is saved.
func (a *App) jobStore() job.Store {
	if a.store == nil {
		return nil
	}
	return secretJobStore{app: a, store: a.store}
}

type secretJobStore struct {
	app   *App
	store *store.Store
}

func (s secretJobStore) SaveJob(record job.Record) error {
	return s.store.SaveJob(record)
}

func (s secretJobStore) FinishJob(record job.Record) error {
	record.Error = s.app.redactAllEnvSecrets(record.Error)
	return s.store.FinishJob(record)
}

func (s secretJobStore) LoadJobs() ([]job.Record, error) {
	return s.store.LoadJobs()
}

func (s secretJobStore) SaveOutput(text string) (string, error) {
	return s.store.SaveOutput(s.app.redactAllEnvSecrets(text))
}
