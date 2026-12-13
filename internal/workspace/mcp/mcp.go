// Package mcp talks the Model Context Protocol to local servers over stdio.
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
)

// Config is one configured MCP server, as the settings dialog edits it.
type Config struct {
	Name    string            `json:"name"`
	Command string            `json:"command"`
	Args    []string          `json:"args,omitempty"`
	Env     map[string]string `json:"env,omitempty"`
	Enabled bool              `json:"enabled"`
}

// Tool is one tool a server advertises.
type Tool struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	InputSchema json.RawMessage `json:"inputSchema,omitempty"`
}

// Result is one tool call's answer, as the model reads it.
type Result struct {
	Text      string
	Image     string
	IsError   bool
	Truncated bool
}

// Client is one running MCP server connection.
type Client struct {
	cfg    Config
	cmd    *exec.Cmd
	enc    *json.Encoder
	mu     sync.Mutex
	nextID int64
	pend   map[int64]chan rpcResult
	tools  []Tool
	failed string
	notify func(string)
	done   chan struct{}
}

type rpcResult struct {
	body json.RawMessage
	err  error
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int64  `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcResponse struct {
	ID     int64           `json:"id"`
	Result json.RawMessage `json:"result,omitempty"`
	Error  *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
	Method string          `json:"method,omitempty"`
	Params json.RawMessage `json:"params,omitempty"`
}

// Start launches the server and waits for its tools.
func Start(ctx context.Context, cfg Config, notify func(string)) (*Client, error) {
	cfg = normalize(cfg)
	if len(cfg.Args) == 0 && cfg.Command == "" {
		return nil, errors.New("mcp server command is empty")
	}
	name, args := cfg.Command, cfg.Args
	cmd := exec.Command(name, args...)
	env := append(os.Environ(), sortedEnv(cfg.Env)...)
	cmd.Env = env
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("start mcp server %s: %w", cfg.Name, err)
	}
	c := &Client{
		cfg: cfg, cmd: cmd, enc: json.NewEncoder(stdin),
		pend: map[int64]chan rpcResult{}, notify: notify, done: make(chan struct{}),
	}
	go c.readLoop(stdout)
	go func() {
		_ = cmd.Wait()
		c.fail("the mcp server exited")
	}()
	if err := c.initialize(ctx); err != nil {
		c.Close()
		return nil, err
	}
	tools, err := c.listTools(ctx)
	if err != nil {
		c.Close()
		return nil, err
	}
	c.tools = tools
	return c, nil
}

// Config returns the server's configuration.
func (c *Client) Config() Config { return c.cfg }

// Tools returns the server's tools.
func (c *Client) Tools() []Tool { return c.tools }

// Failed reports whether the connection died, and why.
func (c *Client) Failed() (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.failed, c.failed != ""
}

// Close ends the server process.
func (c *Client) Close() {
	if c.cmd == nil || c.cmd.Process == nil {
		return
	}
	_ = c.cmd.Process.Kill()
}

// Call runs one tool on the server.
func (c *Client) Call(ctx context.Context, name string, arguments json.RawMessage) (Result, error) {
	params := map[string]any{"name": name}
	if len(arguments) > 0 && string(arguments) != "null" {
		var args any
		if err := json.Unmarshal(arguments, &args); err == nil {
			params["arguments"] = args
		}
	}
	body, err := c.call(ctx, "tools/call", params, 2*time.Minute)
	if err != nil {
		return Result{}, err
	}
	return parseResult(body), nil
}

func (c *Client) initialize(ctx context.Context) error {
	_, err := c.call(ctx, "initialize", map[string]any{
		"protocolVersion": "2024-11-05",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "lingzhu", "version": "0.1.0"},
	}, 15*time.Second)
	if err != nil {
		return err
	}
	c.mu.Lock()
	_ = c.enc.Encode(rpcRequest{JSONRPC: "2.0", Method: "notifications/initialized"})
	c.mu.Unlock()
	return nil
}

func (c *Client) listTools(ctx context.Context) ([]Tool, error) {
	body, err := c.call(ctx, "tools/list", map[string]any{}, 15*time.Second)
	if err != nil {
		return nil, err
	}
	var out struct {
		Tools []Tool `json:"tools"`
	}
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, err
	}
	return out.Tools, nil
}

func (c *Client) call(ctx context.Context, method string, params any, timeout time.Duration) (json.RawMessage, error) {
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	c.mu.Lock()
	if c.failed != "" {
		c.mu.Unlock()
		return nil, errors.New(c.failed)
	}
	c.nextID++
	id := c.nextID
	ch := make(chan rpcResult, 1)
	c.pend[id] = ch
	err := c.enc.Encode(rpcRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params})
	c.mu.Unlock()
	if err != nil {
		return nil, err
	}
	select {
	case res := <-ch:
		return res.body, res.err
	case <-callCtx.Done():
		c.mu.Lock()
		delete(c.pend, id)
		c.mu.Unlock()
		return nil, callCtx.Err()
	}
}

func (c *Client) readLoop(r io.Reader) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var msg rpcResponse
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			continue
		}
		if msg.Method != "" {
			c.note(msg)
			continue
		}
		c.mu.Lock()
		ch, ok := c.pend[msg.ID]
		if ok {
			delete(c.pend, msg.ID)
		}
		c.mu.Unlock()
		if !ok {
			continue
		}
		if msg.Error != nil {
			ch <- rpcResult{err: fmt.Errorf("mcp error %d: %s", msg.Error.Code, msg.Error.Message)}
			continue
		}
		ch <- rpcResult{body: msg.Result}
	}
	_ = scanner.Err()
	c.fail("the mcp server closed its output")
}

func (c *Client) note(msg rpcResponse) {
	if c.notify == nil {
		return
	}
	switch msg.Method {
	case "notifications/message":
		var p struct {
			Level   string `json:"level"`
			Message string `json:"message"`
		}
		if json.Unmarshal(msg.Params, &p) == nil && p.Message != "" {
			c.notify(p.Message)
		}
	case "notifications/tools/list_changed":
		c.notify("tools changed")
	}
}

func (c *Client) fail(reason string) {
	c.mu.Lock()
	if c.failed != "" {
		c.mu.Unlock()
		return
	}
	c.failed = reason
	pend := c.pend
	c.pend = map[int64]chan rpcResult{}
	c.mu.Unlock()
	for _, ch := range pend {
		ch <- rpcResult{err: errors.New(reason)}
	}
	select {
	case <-c.done:
	default:
		close(c.done)
	}
}

func parseResult(body json.RawMessage) Result {
	var raw struct {
		Content []struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Data     string `json:"data"`
			MimeType string `json:"mimeType"`
		} `json:"content"`
		StructuredContent json.RawMessage `json:"structuredContent"`
		IsError           bool            `json:"isError"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return Result{Text: string(body), IsError: true}
	}
	out := Result{IsError: raw.IsError}
	var b strings.Builder
	for _, part := range raw.Content {
		switch part.Type {
		case "text":
			b.WriteString(part.Text)
			b.WriteString("\n")
		case "image":
			mime := part.MimeType
			if mime == "" {
				mime = "image/png"
			}
			out.Image = "data:" + mime + ";base64," + part.Data
		default:
			fmt.Fprintf(&b, "[%s content]\n", part.Type)
		}
	}
	if len(raw.StructuredContent) > 0 && string(raw.StructuredContent) != "null" {
		if b.Len() == 0 {
			b.Write(raw.StructuredContent)
		}
	}
	out.Text = strings.TrimRight(b.String(), "\n")
	return out
}

// normalize trims the configuration's fields.
func normalize(cfg Config) Config {
	cfg.Name = strings.TrimSpace(cfg.Name)
	cfg.Command = strings.TrimSpace(cfg.Command)
	command := cfg.Command
	if command != "" {
		if fields := strings.Fields(command); len(fields) > 0 {
			cfg.Command = fields[0]
			if len(cfg.Args) == 0 && len(fields) > 1 {
				cfg.Args = fields[1:]
			}
		}
	}
	return cfg
}

func sortedEnv(env map[string]string) []string {
	keys := make([]string, 0, len(env))
	for k := range env {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]string, 0, len(keys))
	for _, k := range keys {
		out = append(out, k+"="+env[k])
	}
	return out
}
