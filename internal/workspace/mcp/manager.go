// The MCP server manager: connections keyed by server name.
package mcp

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"
)

// Status is how a server connection stands.
type Status string

const (
	StatusDisabled Status = "disabled"
	StatusFailed   Status = "failed"
	StatusReady    Status = "ready"
	StatusStarting Status = "starting"
)

// Server is one configured server and its live connection.
type Server struct {
	Config Config
	Client *Client
	Err    string

	failures int
	retry    *time.Timer
}

// Status reports the server's standing.
func (s *Server) Status() Status {
	if !s.Config.Enabled {
		return StatusDisabled
	}
	if s.Client != nil {
		if _, dead := s.Client.Failed(); dead {
			return StatusFailed
		}
		return StatusReady
	}
	if s.Err != "" {
		return StatusFailed
	}
	return StatusStarting
}

// Manager owns the connections of every configured server.
type Manager struct {
	mu        sync.Mutex
	servers   map[string]*Server
	order     []string
	cache     map[string][]Tool
	loadTools func(string) []Tool
	saveTools func(string, []Tool)
	onChange  func()
	closed    bool
}

// NewManager makes a manager that calls onChange when connections settle.
func NewManager(onChange func()) *Manager {
	return &Manager{servers: map[string]*Server{}, cache: map[string][]Tool{}, onChange: onChange}
}

// SetToolStore restores saved tools on Configure and persists refreshed tool lists.
func (m *Manager) SetToolStore(load func(string) []Tool, save func(string, []Tool)) {
	m.mu.Lock()
	m.loadTools = load
	m.saveTools = save
	m.mu.Unlock()
}

// Configure replaces the server set, (re)starting enabled servers in the background.
func (m *Manager) Configure(cfgs []Config) {
	m.mu.Lock()
	want := map[string]Config{}
	for _, cfg := range cfgs {
		want[cfg.Name] = cfg
	}
	var stop []*Client
	var start []Config
	var clear []string
	replaced := map[string]bool{}
	for name, srv := range m.servers {
		cfg, ok := want[name]
		if !ok || !sameConfig(srv.Config, cfg) {
			if srv.Client != nil {
				stop = append(stop, srv.Client)
			}
			if srv.retry != nil {
				srv.retry.Stop()
			}
			delete(m.servers, name)
			delete(m.cache, name)
			clear = append(clear, name)
			replaced[name] = true
		}
	}
	m.order = m.order[:0]
	for _, cfg := range cfgs {
		m.order = append(m.order, cfg.Name)
		if _, ok := m.servers[cfg.Name]; ok {
			continue
		}
		if !replaced[cfg.Name] && m.loadTools != nil {
			if loaded := m.loadTools(cfg.Name); len(loaded) > 0 {
				m.cache[cfg.Name] = append([]Tool(nil), loaded...)
			}
		}
		m.servers[cfg.Name] = &Server{Config: cfg}
		if cfg.Enabled {
			start = append(start, cfg)
		}
	}
	onChange := m.onChange
	saveTools := m.saveTools
	m.mu.Unlock()
	for _, cli := range stop {
		cli.Close()
	}
	if saveTools != nil {
		for _, name := range clear {
			saveTools(name, nil)
		}
	}
	for _, cfg := range start {
		go m.start(cfg)
	}
	if onChange != nil {
		onChange()
	}
}

// Servers lists the servers in configuration order.
func (m *Manager) Servers() []Server {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Server, 0, len(m.order))
	for _, name := range m.order {
		if srv, ok := m.servers[name]; ok {
			out = append(out, *srv)
		}
	}
	return out
}

// ToolRef names one server tool.
type ToolRef struct {
	Server string
	Name   string
	Tool   Tool
}

// Instructions joins connected servers' instructions for the model prompt.
func (m *Manager) Instructions() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var parts []string
	for _, name := range m.order {
		srv := m.servers[name]
		if srv == nil || !srv.Config.Enabled || srv.Client == nil {
			continue
		}
		if text := strings.TrimSpace(srv.Client.Instructions()); text != "" {
			parts = append(parts, "## "+name+"\n"+text)
		}
	}
	return strings.Join(parts, "\n\n")
}

// Tools returns every enabled server's tools, including saved lists before a server reconnects.
func (m *Manager) Tools() []ToolRef {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []ToolRef
	for _, name := range m.order {
		srv := m.servers[name]
		if srv == nil || !srv.Config.Enabled {
			continue
		}
		var tools []Tool
		if srv.Client != nil {
			tools = srv.Client.Tools()
		} else {
			tools = m.cache[name]
		}
		for _, tool := range tools {
			out = append(out, ToolRef{Server: name, Name: tool.Name, Tool: tool})
		}
	}
	return out
}

// Call runs one tool, restarting a dead server once.
func (m *Manager) Call(ctx context.Context, server, name string, arguments []byte) (Result, error) {
	cli, err := m.client(ctx, server)
	if err != nil {
		return Result{}, err
	}
	res, err := cli.Call(ctx, name, arguments)
	if err != nil {
		if _, dead := cli.Failed(); dead {
			if cli2 := m.restart(ctx, server); cli2 != nil {
				return cli2.Call(ctx, name, arguments)
			}
		}
		return Result{}, err
	}
	return res, nil
}

// Close ends every connection and stops pending reconnect attempts.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	for _, srv := range m.servers {
		if srv.retry != nil {
			srv.retry.Stop()
		}
		if srv.Client != nil {
			srv.Client.Close()
		}
	}
	m.servers = map[string]*Server{}
}

// start launches one server and records its tools or schedules a retry after failure.
func (m *Manager) start(cfg Config) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cli, err := Start(ctx, cfg, func(message string) { m.notify(cfg.Name, message) })
	var saved []Tool
	var onChange func()
	var saveTools func(string, []Tool)
	m.mu.Lock()
	srv := m.servers[cfg.Name]
	if srv == nil || !sameConfig(srv.Config, cfg) || m.closed {
		m.mu.Unlock()
		if cli != nil {
			cli.Close()
		}
		return
	}
	if srv.retry != nil {
		srv.retry.Stop()
		srv.retry = nil
	}
	if err != nil {
		srv.Err = err.Error()
		srv.Client = nil
		srv.failures++
		m.scheduleRetryLocked(srv, cfg)
	} else {
		srv.Client = cli
		srv.Err = ""
		srv.failures = 0
		saved = cli.Tools()
		m.cache[cfg.Name] = append([]Tool(nil), saved...)
	}
	onChange = m.onChange
	saveTools = m.saveTools
	m.mu.Unlock()
	if err == nil && saveTools != nil {
		saveTools(cfg.Name, saved)
	}
	if onChange != nil {
		onChange()
	}
}

// scheduleRetryLocked arms a backoff retry for a server whose start failed.
func (m *Manager) scheduleRetryLocked(srv *Server, cfg Config) {
	delay := 5 * time.Second
	for retry := 1; retry < srv.failures && delay < time.Minute; retry++ {
		delay = min(delay*2, time.Minute)
	}
	srv.retry = time.AfterFunc(delay, func() {
		m.mu.Lock()
		current := m.servers[cfg.Name]
		ready := !m.closed && current == srv && current.Config.Enabled && current.Client == nil
		m.mu.Unlock()
		if ready {
			m.start(cfg)
		}
	})
}

// notify reacts to server notifications, reloading tools when the server announces a change.
func (m *Manager) notify(name, message string) {
	if message != "tools changed" {
		return
	}
	go m.refreshTools(name)
}

// refreshTools reloads one connected server's tool list and saves it.
func (m *Manager) refreshTools(name string) {
	m.mu.Lock()
	srv := m.servers[name]
	var cli *Client
	if srv != nil && srv.Client != nil {
		if _, dead := srv.Client.Failed(); !dead {
			cli = srv.Client
		}
	}
	m.mu.Unlock()
	if cli == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	tools, err := cli.listTools(ctx)
	if err != nil {
		return
	}
	cli.setTools(tools)
	m.mu.Lock()
	current := m.servers[name]
	if current == nil || current.Client != cli {
		m.mu.Unlock()
		return
	}
	m.cache[name] = append([]Tool(nil), tools...)
	onChange := m.onChange
	saveTools := m.saveTools
	m.mu.Unlock()
	if saveTools != nil {
		saveTools(name, tools)
	}
	if onChange != nil {
		onChange()
	}
}

func (m *Manager) client(ctx context.Context, name string) (*Client, error) {
	m.mu.Lock()
	srv := m.servers[name]
	m.mu.Unlock()
	if srv == nil {
		return nil, fmt.Errorf("unknown mcp server %q", name)
	}
	if !srv.Config.Enabled {
		return nil, fmt.Errorf("mcp server %s is disabled", name)
	}
	if srv.Client != nil {
		if _, dead := srv.Client.Failed(); !dead {
			return srv.Client, nil
		}
	}
	if cli := m.restart(ctx, name); cli != nil {
		return cli, nil
	}
	if srv.Err != "" {
		return nil, fmt.Errorf("mcp server %s: %s", name, srv.Err)
	}
	return nil, fmt.Errorf("mcp server %s is not connected", name)
}

func (m *Manager) restart(ctx context.Context, name string) *Client {
	m.mu.Lock()
	srv := m.servers[name]
	m.mu.Unlock()
	if srv == nil || !srv.Config.Enabled {
		return nil
	}
	cfg := srv.Config
	callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cli, err := Start(callCtx, cfg, func(message string) { m.notify(name, message) })
	m.mu.Lock()
	current := m.servers[name]
	if current == nil || !sameConfig(current.Config, cfg) || m.closed {
		m.mu.Unlock()
		if cli != nil {
			cli.Close()
		}
		return nil
	}
	if err != nil {
		if current.Client != nil {
			current.Client.Close()
		}
		current.Err = err.Error()
		current.Client = nil
		current.failures++
		m.scheduleRetryLocked(current, cfg)
		onChange := m.onChange
		m.mu.Unlock()
		if onChange != nil {
			onChange()
		}
		return nil
	}
	if current.Client != nil {
		if _, dead := current.Client.Failed(); !dead {
			existing := current.Client
			m.mu.Unlock()
			cli.Close()
			return existing
		}
		current.Client.Close()
	}
	current.Client = cli
	current.Err = ""
	current.failures = 0
	if current.retry != nil {
		current.retry.Stop()
		current.retry = nil
	}
	tools := cli.Tools()
	m.cache[name] = append([]Tool(nil), tools...)
	onChange := m.onChange
	saveTools := m.saveTools
	m.mu.Unlock()
	if saveTools != nil {
		saveTools(name, tools)
	}
	if onChange != nil {
		onChange()
	}
	return cli
}

func sameConfig(a, b Config) bool {
	if a.Name != b.Name || a.Command != b.Command || a.URL != b.URL || a.Enabled != b.Enabled {
		return false
	}
	if !slices.Equal(a.Args, b.Args) {
		return false
	}
	if !sameMap(a.Env, b.Env) || !sameMap(a.Headers, b.Headers) {
		return false
	}
	return true
}

func sameMap(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// DisplayName is the server's name for the interface.
func (s Server) DisplayName() string {
	if strings.TrimSpace(s.Config.Name) != "" {
		return s.Config.Name
	}
	return strings.TrimSpace(s.Config.Command)
}
