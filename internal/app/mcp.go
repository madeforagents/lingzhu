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
	a.mcp.SetToolStore(a.loadMCPTools, a.saveMCPTools)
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
		if headers, err := loadMCPHeaders(cfgs[i].Name); err == nil && len(headers) > 0 {
			if cfgs[i].Headers == nil {
				cfgs[i].Headers = map[string]string{}
			}
			maps.Copy(cfgs[i].Headers, headers)
		}
	}
	a.mcpConfigs = cfgs
	a.mcp.Configure(cfgs)
}

// mcpInstructions returns connected MCP servers' instructions for the model prompt.
func (a *App) mcpInstructions() string {
	if a.mcp == nil {
		return ""
	}
	return a.mcp.Instructions()
}

// mcpToolCacheKey names the saved tool list of one server in app state.
func mcpToolCacheKey(name string) string {
	return "mcp_tools:" + name
}

// loadMCPTools reads a server's saved tool list, so its tools are available before it connects.
func (a *App) loadMCPTools(name string) []mcp.Tool {
	if a.store == nil {
		return nil
	}
	value, ok, err := a.store.LoadState(mcpToolCacheKey(name))
	if err != nil || !ok || value == "" {
		return nil
	}
	var tools []mcp.Tool
	if json.Unmarshal([]byte(value), &tools) != nil {
		return nil
	}
	return tools
}

// saveMCPTools persists a server's tool list after it starts or refreshes.
func (a *App) saveMCPTools(name string, tools []mcp.Tool) {
	data, err := json.Marshal(tools)
	if err != nil {
		return
	}
	a.update(func() {
		if a.closed || a.store == nil {
			return
		}
		_ = a.store.SaveState(mcpToolCacheKey(name), string(data))
	})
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
		if len(cfg.Headers) > 0 {
			keys := make(map[string]string, len(cfg.Headers))
			for k := range cfg.Headers {
				keys[k] = ""
			}
			stripped[i].Headers = keys
			if data, err := json.Marshal(cfg.Headers); err == nil {
				_ = credentials.SaveHeaders(cfg.Name, data)
			}
		} else {
			_ = credentials.DeleteHeaders(cfg.Name)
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

// loadMCPHeaders reads one server's HTTP header values from the secret store.
func loadMCPHeaders(name string) (map[string]string, error) {
	data, err := credentials.LoadHeaders(name)
	if err != nil || len(data) == 0 {
		return nil, err
	}
	var headers map[string]string
	if err := json.Unmarshal(data, &headers); err != nil {
		return nil, err
	}
	return headers, nil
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
	if cfg.Name == "" || cfg.Command == "" && cfg.URL == "" {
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
	_ = credentials.DeleteHeaders(name)
	a.saveMCPServers()
}

// normalizeMCPConfig trims a configuration from the settings form.
func normalizeMCPConfig(cfg mcp.Config) mcp.Config {
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.Command = strings.TrimSpace(cfg.Command)
	cfg.URL = strings.TrimSpace(cfg.URL)
	command := cfg.Command
	if fields := splitCommandArgs(command); len(fields) > 1 && len(cfg.Args) == 0 {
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
	headers := map[string]string{}
	for k, v := range cfg.Headers {
		k = strings.TrimSpace(k)
		if k != "" {
			headers[k] = strings.TrimSpace(v)
		}
	}
	if len(headers) == 0 {
		cfg.Headers = nil
	} else {
		cfg.Headers = headers
	}
	return cfg
}
