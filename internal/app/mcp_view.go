package app

import (
	"fmt"
	"sort"
	"strings"

	"lingzhu/internal/ui/views"
	"lingzhu/internal/workspace/mcp"

	"github.com/egoist/mygo/ui"
)

// mcpView is the MCP settings dialog's state.
type mcpView struct {
	open     *ui.Signal[bool]
	selected *ui.Signal[string]
	name     *ui.Signal[string]
	command  *ui.Signal[string]
	args     *ui.Signal[string]
	env      *ui.Signal[string]
	url      *ui.Signal[string]
	headers  *ui.Signal[string]
	enabled  *ui.Signal[bool]
	loaded   string
}

func newMCPView() mcpView {
	return mcpView{
		open:     ui.NewSignal(false),
		selected: ui.NewSignal(""),
		name:     ui.NewSignal(""),
		command:  ui.NewSignal(""),
		args:     ui.NewSignal(""),
		env:      ui.NewSignal(""),
		url:      ui.NewSignal(""),
		headers:  ui.NewSignal(""),
		enabled:  ui.NewSignal(true),
	}
}

// openMCPSettings shows the MCP settings and loads the first server's form.
func (a *App) openMCPSettings() {
	a.loadMCPForm()
	a.view.mcp.open.Set(true)
}

// loadMCPForm fills the form from the selected configuration.
func (a *App) loadMCPForm() {
	v := &a.view.mcp
	name := v.selected.Peek()
	cfg := a.mcpServerByName(name)
	if cfg == nil && len(a.mcpConfigs) > 0 {
		cfg = &a.mcpConfigs[0]
		name = cfg.Name
		v.selected.Set(name)
	}
	if cfg == nil {
		return
	}
	if v.loaded == cfg.Name && v.name.Peek() != "" {
		return
	}
	v.loaded = cfg.Name
	v.name.Set(cfg.Name)
	v.command.Set(cfg.Command)
	v.args.Set(formatMCPArgs(cfg.Args))
	v.env.Set(formatMCPEnv(cfg.Env))
	v.url.Set(cfg.URL)
	v.headers.Set(formatMCPHeaders(cfg.Headers))
	v.enabled.Set(cfg.Enabled)
}

// mcpSettingsDialog draws the MCP server settings over the window while open.
func (a *App) mcpSettingsDialog() {
	v := a.view.mcp
	ui.Watch(v.selected.Get, func(_, _ string) { a.loadMCPForm() })
	views.MCPSettingsDialog(views.MCPSettingsProps{
		Rev:        a.view.mcpRev,
		Open:       v.open,
		Text:       a.text,
		Entries:    func() []views.MCPEntry { return a.mcpEntries() },
		SelectedID: func() string { return v.selected.Get() },
		Form: views.MCPForm{
			Name: v.name, Command: v.command, Args: v.args, Env: v.env,
			URL: v.url, Headers: v.headers, Enabled: v.enabled,
		},
		Error: func() string { return a.settingsErr },
		OnSelect: func(name string) {
			v.loaded = ""
			v.selected.Set(name)
			a.loadMCPForm()
			a.touchScopes(scopeMCP)
		},
		OnAdd: func() {
			v.loaded = ""
			v.selected.Set("")
			v.name.Set("")
			v.command.Set("")
			v.args.Set("")
			v.env.Set("")
			v.url.Set("")
			v.headers.Set("")
			v.enabled.Set(true)
			a.touchScopes(scopeMCP)
		},
		OnSave: func() { a.saveMCPForm() },
		OnDelete: func() {
			name := v.selected.Peek()
			if name == "" {
				name = v.name.Peek()
			}
			if name != "" {
				a.deleteMCPServer(name)
				v.loaded = ""
				if len(a.mcpConfigs) > 0 {
					v.selected.Set(a.mcpConfigs[0].Name)
				} else {
					v.selected.Set("")
				}
				a.loadMCPForm()
			}
		},
	})
}

// mcpEntries builds the server list with each one's standing.
func (a *App) mcpEntries() []views.MCPEntry {
	a.view.mcpRev.Get()
	if a.mcp == nil {
		out := make([]views.MCPEntry, 0, len(a.mcpConfigs))
		for _, cfg := range a.mcpConfigs {
			out = append(out, views.MCPEntry{Name: cfg.Name, Status: a.text.McpStatusDisabled()})
		}
		return out
	}
	servers := a.mcp.Servers()
	toolsByServer := map[string]int{}
	if a.mcp != nil {
		for _, ref := range a.mcp.Tools() {
			toolsByServer[ref.Server]++
		}
	}
	out := make([]views.MCPEntry, 0, len(servers))
	for _, srv := range servers {
		status := srv.Status()
		label := a.text.McpStatusDisabled()
		connected := false
		switch status {
		case mcp.StatusReady:
			label = a.text.McpStatusReady()
			connected = true
		case mcp.StatusFailed:
			label = a.text.McpStatusFailed()
			if srv.Err != "" {
				label += ": " + srv.Err
			}
		case mcp.StatusStarting:
			label = a.text.McpStatusStarting()
		}
		out = append(out, views.MCPEntry{
			Name: srv.Config.Name, Status: label, Tools: toolsByServer[srv.Config.Name], Connected: connected,
		})
	}
	return out
}

// saveMCPForm reads the form back into a configuration and persists it.
func (a *App) saveMCPForm() {
	v := a.view.mcp
	cfg := mcp.Config{
		Name:    strings.TrimSpace(v.name.Peek()),
		Command: strings.TrimSpace(v.command.Peek()),
		Args:    splitCommandArgs(v.args.Peek()),
		Env:     parseMCPEnv(v.env.Peek()),
		URL:     strings.TrimSpace(v.url.Peek()),
		Headers: parseMCPHeaders(v.headers.Peek()),
		Enabled: v.enabled.Peek(),
	}
	if cfg.Name == "" {
		a.settingsErr = a.text.ErrSaveSettings() + "mcp server name is empty"
		a.touchScopes(scopeMCP)
		return
	}
	if cfg.Command == "" && cfg.URL == "" {
		a.settingsErr = a.text.ErrSaveSettings() + "mcp server command or URL is empty"
		a.touchScopes(scopeMCP)
		return
	}
	a.settingsErr = ""
	v.selected.Set(cfg.Name)
	a.upsertMCPServer(cfg)
}

// formatMCPArgs quotes arguments that need it so the editor preserves spaces and quotes.
func formatMCPArgs(args []string) string {
	parts := make([]string, len(args))
	for i, arg := range args {
		if arg != "" && !strings.ContainsAny(arg, " \t\n\"'") {
			parts[i] = arg
			continue
		}
		escaped := strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(arg)
		parts[i] = `"` + escaped + `"`
	}
	return strings.Join(parts, " ")
}

// formatMCPHeaders renders header values as "Name: value" lines, sorted.
func formatMCPHeaders(headers map[string]string) string {
	if len(headers) == 0 {
		return ""
	}
	keys := make([]string, 0, len(headers))
	for k := range headers {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		lines = append(lines, fmt.Sprintf("%s: %s", k, headers[k]))
	}
	return strings.Join(lines, "\n")
}

// parseMCPHeaders reads Header: value lines into a map.
func parseMCPHeaders(text string) map[string]string {
	headers := map[string]string{}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key != "" {
			headers[key] = strings.TrimSpace(value)
		}
	}
	if len(headers) == 0 {
		return nil
	}
	return headers
}

// formatMCPEnv renders an env map as KEY=VALUE lines, sorted.
func formatMCPEnv(env map[string]string) string {
	if len(env) == 0 {
		return ""
	}
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	lines := make([]string, 0, len(keys))
	for _, k := range keys {
		lines = append(lines, fmt.Sprintf("%s=%s", k, env[k]))
	}
	return strings.Join(lines, "\n")
}

// parseMCPEnv reads KEY=VALUE lines into a map.
func parseMCPEnv(text string) map[string]string {
	env := map[string]string{}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		if key != "" {
			env[key] = value
		}
	}
	if len(env) == 0 {
		return nil
	}
	return env
}
