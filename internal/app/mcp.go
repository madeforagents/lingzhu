package app

import (
	"encoding/json"
	"maps"
	"strings"

	"lingzhu/internal/storage/credentials"
	"lingzhu/internal/workspace/mcp"
)

// loadMCPServers reads the configured MCP servers, merging each one's env values from the secret store.
func (a *App) loadMCPServers() {
	a.mcp = mcp.NewManager(func() { a.update(func() { a.touch() }) })
	if a.store == nil {
		return
	}
	cfgs, err := a.store.LoadMCPServers()
	if err != nil {
		a.loadErr = a.text.ErrLoadSettings() + err.Error()
		return
	}
	for i := range cfgs {
		if env, err := loadMCPEnv(cfgs[i].Name); err == nil && len(env) > 0 {
			if cfgs[i].Env == nil {
				cfgs[i].Env = map[string]string{}
			}
			maps.Copy(cfgs[i].Env, env)
		}
	}
	a.mcpConfigs = cfgs
	a.mcp.Configure(cfgs)
}

// saveMCPServers persists the configurations, keeping env values in the secret store.
func (a *App) saveMCPServers() {
	stripped := make([]mcp.Config, len(a.mcpConfigs))
	for i, cfg := range a.mcpConfigs {
		stripped[i] = cfg
		if len(cfg.Env) > 0 {
			keys := make(map[string]string, len(cfg.Env))
			for k := range cfg.Env {
				keys[k] = ""
			}
			stripped[i].Env = keys
			if data, err := json.Marshal(cfg.Env); err == nil {
				_ = credentials.SaveEnv(cfg.Name, data)
			}
		} else {
			_ = credentials.DeleteEnv(cfg.Name)
		}
	}
	if a.store != nil {
		if err := a.store.SaveMCPServers(stripped); err != nil {
			a.settingsErr = a.text.ErrSaveSettings() + err.Error()
		}
	}
	if a.mcp != nil {
		a.mcp.Configure(a.mcpConfigs)
	}
	a.touch()
}

// loadMCPEnv reads one server's env values from the secret store.
func loadMCPEnv(name string) (map[string]string, error) {
	data, err := credentials.LoadEnv(name)
	if err != nil || len(data) == 0 {
		return nil, err
	}
	var env map[string]string
	if err := json.Unmarshal(data, &env); err != nil {
		return nil, err
	}
	return env, nil
}

// mcpServerByName returns the configuration with name, or nil.
func (a *App) mcpServerByName(name string) *mcp.Config {
	for i := range a.mcpConfigs {
		if a.mcpConfigs[i].Name == name {
			return &a.mcpConfigs[i]
		}
	}
	return nil
}

// upsertMCPServer adds or replaces one configuration and restarts connections.
func (a *App) upsertMCPServer(cfg mcp.Config) {
	cfg = normalizeMCPConfig(cfg)
	if cfg.Name == "" || cfg.Command == "" {
		return
	}
	if old := a.mcpServerByName(cfg.Name); old != nil {
		*old = cfg
	} else {
		a.mcpConfigs = append(a.mcpConfigs, cfg)
	}
	a.saveMCPServers()
}

// deleteMCPServer forgets one configuration and its secrets.
func (a *App) deleteMCPServer(name string) {
	out := a.mcpConfigs[:0]
	for _, cfg := range a.mcpConfigs {
		if cfg.Name != name {
			out = append(out, cfg)
		}
	}
	a.mcpConfigs = out
	_ = credentials.DeleteEnv(name)
	a.saveMCPServers()
}

// normalizeMCPConfig trims a configuration from the settings form.
func normalizeMCPConfig(cfg mcp.Config) mcp.Config {
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.Command = strings.TrimSpace(cfg.Command)
	command := cfg.Command
	if fields := strings.Fields(command); len(fields) > 1 && len(cfg.Args) == 0 {
		cfg.Command = fields[0]
		cfg.Args = fields[1:]
	}
	args := cfg.Args[:0]
	for _, arg := range cfg.Args {
		if strings.TrimSpace(arg) != "" {
			args = append(args, arg)
		}
	}
	cfg.Args = args
	env := map[string]string{}
	for k, v := range cfg.Env {
		k = strings.TrimSpace(k)
		if k != "" {
			env[k] = v
		}
	}
	if len(env) == 0 {
		cfg.Env = nil
	} else {
		cfg.Env = env
	}
	return cfg
}
