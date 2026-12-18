package app

import (
	"context"
	"errors"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/storage/credentials"
	"lingzhu/internal/storage/store"
	"lingzhu/internal/workspace/job"
	envsecrets "lingzhu/internal/workspace/secrets"
	"lingzhu/internal/workspace/tool"
)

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

// persistEnvSecrets stores the secret metadata list in the database.
func (a *App) persistEnvSecrets(list []store.EnvSecret) error {
	if a.store == nil {
		return nil
	}
	return a.store.SaveEnvSecrets(append([]store.EnvSecret(nil), list...))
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
	a.secrets.Load(list)
}

// envSecretPrompt lists effective secret names and scopes for the system prompt, never values.
func (a *App) envSecretPrompt(workspace string) string {
	return a.secrets.Prompt(workspace)
}

// envSecretValues returns the effective secret values injected into shell commands.
func (a *App) envSecretValues(workspace string) map[string]string {
	return a.secrets.Values(workspace)
}

// redactEnvSecrets scrubs secret values configured for a workspace from text.
func (a *App) redactEnvSecrets(workspace, text string) string {
	return a.secrets.Redact(workspace, text)
}

// redactAllEnvSecrets scrubs every stored secret value, for output not tied to one workspace.
func (a *App) redactAllEnvSecrets(text string) string {
	return a.secrets.RedactAll(text)
}

// findEffectiveEnvSecret finds a secret's metadata and value when it is actually stored.
func (a *App) findEffectiveEnvSecret(project, name string) (store.EnvSecret, string, bool) {
	return a.secrets.Find(project, name)
}

// saveEnvSecret stores one secret's value in the vault and its metadata in the database.
func (a *App) saveEnvSecret(scope, project, name, value string) error {
	return a.secrets.Save(scope, project, name, value)
}

// deleteEnvSecret removes a stored secret and retires its value for redaction.
func (a *App) deleteEnvSecret(scope, project, name string) error {
	return a.secrets.Delete(scope, project, name)
}

// requestSecret returns an existing secret's status or waits for the user to provide a new one.
func (a *App) requestSecret(ctx context.Context, convID uint64, workspace string, req tool.SecretRequest) (tool.SecretResult, error) {
	project := envsecrets.ProjectKey(workspace)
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
	if err := envsecrets.ValidateValue(value); err != nil {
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
