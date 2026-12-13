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
	mu       sync.Mutex
	servers  map[string]*Server
	order    []string
	onChange func()
}

// NewManager makes a manager that calls onChange when connections settle.
func NewManager(onChange func()) *Manager {
	return &Manager{servers: map[string]*Server{}, onChange: onChange}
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
	for name, srv := range m.servers {
		cfg, ok := want[name]
		if !ok || !sameConfig(srv.Config, cfg) {
			if srv.Client != nil {
				stop = append(stop, srv.Client)
			}
			delete(m.servers, name)
		}
	}
	m.order = m.order[:0]
	for _, cfg := range cfgs {
		m.order = append(m.order, cfg.Name)
		if _, ok := m.servers[cfg.Name]; ok {
			continue
		}
		m.servers[cfg.Name] = &Server{Config: cfg}
		if cfg.Enabled {
			start = append(start, cfg)
		}
	}
	onChange := m.onChange
	m.mu.Unlock()
	for _, cli := range stop {
		cli.Close()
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

// Tools returns every connected server's tools.
func (m *Manager) Tools() []ToolRef {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []ToolRef
	for _, name := range m.order {
		srv := m.servers[name]
		if srv == nil || srv.Client == nil {
			continue
		}
		for _, tool := range srv.Client.Tools() {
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

// Close ends every connection.
func (m *Manager) Close() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, srv := range m.servers {
		if srv.Client != nil {
			srv.Client.Close()
		}
	}
	m.servers = map[string]*Server{}
}

func (m *Manager) start(cfg Config) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cli, err := Start(ctx, cfg, func(string) {})
	m.mu.Lock()
	srv := m.servers[cfg.Name]
	if srv == nil {
		m.mu.Unlock()
		if cli != nil {
			cli.Close()
		}
		return
	}
	if err != nil {
		srv.Err = err.Error()
		srv.Client = nil
	} else {
		srv.Client = cli
		srv.Err = ""
	}
	onChange := m.onChange
	m.mu.Unlock()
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
	callCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cli, err := Start(callCtx, srv.Config, func(string) {})
	m.mu.Lock()
	defer m.mu.Unlock()
	current := m.servers[name]
	if current == nil {
		if cli != nil {
			cli.Close()
		}
		return nil
	}
	if err != nil {
		current.Err = err.Error()
		current.Client = nil
		return nil
	}
	if current.Client != nil {
		if _, dead := current.Client.Failed(); !dead {
			cli.Close()
			return current.Client
		}
		current.Client.Close()
	}
	current.Client = cli
	current.Err = ""
	return cli
}

func sameConfig(a, b Config) bool {
	if a.Name != b.Name || a.Command != b.Command || a.Enabled != b.Enabled {
		return false
	}
	if !slices.Equal(a.Args, b.Args) {
		return false
	}
	if len(a.Env) != len(b.Env) {
		return false
	}
	for k, v := range a.Env {
		if b.Env[k] != v {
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
