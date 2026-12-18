package store

import (
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/assistant/provider"
	"lingzhu/internal/workspace/mcp"
)

// LoadLastModel reads the model the user chose last, which conversations without one start from.
func (s *Store) LoadLastModel() (provider.Ref, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM app_state WHERE key = 'last_model'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return provider.Ref{}, nil
	}
	if err != nil {
		return provider.Ref{}, err
	}
	var ref provider.Ref
	if err := json.Unmarshal([]byte(value), &ref); err != nil {
		return provider.Ref{}, err
	}
	return ref, nil
}

// SaveLastModel writes the model the user chose last.
func (s *Store) SaveLastModel(ref provider.Ref) error {
	data, err := json.Marshal(ref)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES ('last_model', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		string(data),
	)
	return err
}

// LoadTimelineStyle reads how the timeline shows calls: grouped, separate, or empty for grouped.
func (s *Store) LoadTimelineStyle() (string, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM app_state WHERE key = 'timeline_style'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return value, nil
}

// SaveTimelineStyle writes how the timeline shows tool calls.
func (s *Store) SaveTimelineStyle(style string) error {
	_, err := s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES ('timeline_style', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		style,
	)
	return err
}

// LoadTimelinePlaces reads where each conversation's timeline was last being read, keyed by conversation id.
func (s *Store) LoadTimelinePlaces() (map[string]string, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM app_state WHERE key = 'timeline_places'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, err
	}
	var places map[string]string
	if err := json.Unmarshal([]byte(value), &places); err != nil {
		return nil, err
	}
	if places == nil {
		places = map[string]string{}
	}
	return places, nil
}

// SaveTimelinePlaces writes where each conversation's timeline was last being read.
func (s *Store) SaveTimelinePlaces(places map[string]string) error {
	data, err := json.Marshal(places)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES ('timeline_places', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		string(data),
	)
	return err
}

// LoadThemeVariant reads the appearance theme's name, or empty for the default warm theme.
func (s *Store) LoadThemeVariant() (string, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM app_state WHERE key = 'theme_variant'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return value, nil
}

// SaveThemeVariant writes the appearance theme's name.
func (s *Store) SaveThemeVariant(variant string) error {
	_, err := s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES ('theme_variant', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		variant,
	)
	return err
}

// LoadWebSearchProvider reads the web search provider choice: auto, exa or tavily.
func (s *Store) LoadWebSearchProvider() (string, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM app_state WHERE key = 'websearch_provider'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return value, nil
}

// SaveWebSearchProvider writes the web search provider choice.
func (s *Store) SaveWebSearchProvider(provider string) error {
	_, err := s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES ('websearch_provider', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		provider,
	)
	return err
}

// LoadNotifications reads whether desktop notifications may show, true until the user turns them off.
func (s *Store) LoadNotifications() (bool, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM app_state WHERE key = 'notifications'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return true, nil
	}
	if err != nil {
		return true, err
	}
	return value != "off", nil
}

// SaveNotifications writes whether desktop notifications may show.
func (s *Store) SaveNotifications(enabled bool) error {
	value := "on"
	if !enabled {
		value = "off"
	}
	_, err := s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES ('notifications', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		value,
	)
	return err
}

// LoadRecentWorkspaces reads the folders the user chose lately, newest first.
func (s *Store) LoadRecentWorkspaces() ([]string, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM app_state WHERE key = 'recent_workspaces'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var paths []string
	if err := json.Unmarshal([]byte(value), &paths); err != nil {
		return nil, err
	}
	return paths, nil
}

// SaveRecentWorkspaces writes the folders the user chose lately, newest first.
func (s *Store) SaveRecentWorkspaces(paths []string) error {
	data, err := json.Marshal(paths)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES ('recent_workspaces', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		string(data),
	)
	return err
}

// LoadMCPServers reads the configured MCP servers.
func (s *Store) LoadMCPServers() ([]mcp.Config, error) {
	var value string
	err := s.db.QueryRow("SELECT value FROM app_state WHERE key = 'mcp_servers'").Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []mcp.Config
	if err := json.Unmarshal([]byte(value), &out); err != nil {
		return nil, err
	}
	return out, nil
}

// SaveMCPServers writes the configured MCP servers.
func (s *Store) SaveMCPServers(cfgs []mcp.Config) error {
	data, err := json.Marshal(cfgs)
	if err != nil {
		return err
	}
	_, err = s.db.Exec(
		"INSERT INTO app_state (key, value) VALUES ('mcp_servers', ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
		string(data),
	)
	return err
}

// LoadProviders reads the configured providers.
func (s *Store) LoadProviders() ([]provider.Config, error) {
	rows, err := s.db.Query(`SELECT id, preset, name, base_url, chat_path, models_path,
		key_required, models_json FROM provider_configs ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []provider.Config
	for rows.Next() {
		var (
			cfg       provider.Config
			preset    string
			keyNeeded int
			models    string
		)
		if err := rows.Scan(&cfg.ID, &preset, &cfg.Name, &cfg.BaseURL,
			&cfg.ChatPath, &cfg.ModelsPath, &keyNeeded, &models); err != nil {
			return nil, err
		}
		cfg.Preset = provider.PresetID(preset)
		cfg.KeyRequired = keyNeeded != 0
		if models != "" {
			if err := json.Unmarshal([]byte(models), &cfg.Models); err != nil {
				cfg.Models = nil
			}
		}
		out = append(out, cfg)
	}
	return out, rows.Err()
}

// SaveProvider adds or updates a provider.
func (s *Store) SaveProvider(cfg provider.Config) error {
	models, err := json.Marshal(cfg.Models)
	if err != nil {
		return err
	}
	now := time.Now().UnixNano()
	_, err = s.db.Exec(
		`INSERT INTO provider_configs
		(id, preset, name, base_url, chat_path, models_path, key_required, models_json, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			preset = excluded.preset,
			name = excluded.name,
			base_url = excluded.base_url,
			chat_path = excluded.chat_path,
			models_path = excluded.models_path,
			key_required = excluded.key_required,
			models_json = excluded.models_json`,
		cfg.ID, string(cfg.Preset), cfg.Name, cfg.BaseURL, cfg.ChatPath, cfg.ModelsPath,
		boolInt(cfg.KeyRequired), string(models), now,
	)
	return err
}

// DeleteProvider removes a provider.
func (s *Store) DeleteProvider(id string) error {
	_, err := s.db.Exec("DELETE FROM provider_configs WHERE id = ?", id)
	return err
}

// LoadPermissionRules reads the approvals the user chose to remember.
func (s *Store) LoadPermissionRules() ([]permission.Rule, error) {
	rows, err := s.db.Query("SELECT action, resource FROM permission_rules ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []permission.Rule
	for rows.Next() {
		var rule permission.Rule
		if err := rows.Scan(&rule.Action, &rule.Resource); err != nil {
			return nil, err
		}
		rule.Effect = permission.Allow
		out = append(out, rule)
	}
	return out, rows.Err()
}

// DeletePermissionRule forgets one remembered approval.
func (s *Store) DeletePermissionRule(action, resource string) error {
	_, err := s.db.Exec(`DELETE FROM permission_rules WHERE action = ? AND resource = ?`, action, resource)
	return err
}

// SavePermissionRule remembers one approval.
func (s *Store) SavePermissionRule(rule permission.Rule) error {
	if rule.Action == "" || rule.Resource == "" {
		return nil
	}
	_, err := s.db.Exec(
		`INSERT INTO permission_rules (action, resource, created_at) VALUES (?, ?, ?)
		 ON CONFLICT(action, resource) DO NOTHING`,
		rule.Action, rule.Resource, time.Now().UnixNano(),
	)
	return err
}
