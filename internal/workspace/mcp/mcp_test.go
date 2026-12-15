package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// TestMain runs the fake server loop when the test binary is spawned as a server.
func TestMain(m *testing.M) {
	if os.Getenv("LINGZHU_MCP_FAKE") == "1" {
		runFakeServer()
		return
	}
	os.Exit(m.Run())
}

func runFakeServer() {
	enc := json.NewEncoder(os.Stdout)
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	listCalls := 0
	echoTool := map[string]any{
		"name": "echo", "description": "Echo text back",
		"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
	}
	secondTool := map[string]any{
		"name": "second", "description": "Second tool",
		"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
	}
	changedTool := map[string]any{
		"name": "changed", "description": "Changed tool",
		"inputSchema": map[string]any{"type": "object", "properties": map[string]any{}},
	}
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var req struct {
			ID     *int64          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if json.Unmarshal([]byte(line), &req) != nil || req.ID == nil {
			continue
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2024-11-05", "capabilities": map[string]any{}, "serverInfo": map[string]any{"name": "fake", "version": "0"}}
		case "tools/list":
			listCalls++
			var p struct {
				Cursor string `json:"cursor"`
			}
			_ = json.Unmarshal(req.Params, &p)
			switch {
			case os.Getenv("LINGZHU_MCP_PAGINATED") == "1" && p.Cursor == "":
				result = map[string]any{"tools": []any{echoTool}, "nextCursor": "page-2"}
			case os.Getenv("LINGZHU_MCP_PAGINATED") == "1" && p.Cursor == "page-2":
				result = map[string]any{"tools": []any{secondTool}}
			case os.Getenv("LINGZHU_MCP_DYNAMIC") == "1" && listCalls > 1:
				result = map[string]any{"tools": []any{changedTool}}
			default:
				result = map[string]any{"tools": []any{echoTool}}
			}
		case "tools/call":
			var p struct {
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			text, _ := p.Arguments["text"].(string)
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "echo:" + text}}}
		default:
			result = map[string]any{}
		}
		_ = enc.Encode(map[string]any{"jsonrpc": "2.0", "id": *req.ID, "result": result})
	}
	_ = scanner.Err()
}

// A server starts, lists its tools, and answers a call.
func TestStartAndCall(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cli, err := Start(ctx, Config{
		Name:    "fake",
		Command: os.Args[0],
		Env:     map[string]string{"LINGZHU_MCP_FAKE": "1"},
		Enabled: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	if len(cli.Tools()) != 1 || cli.Tools()[0].Name != "echo" {
		t.Fatalf("tools: %+v", cli.Tools())
	}
	res, err := cli.Call(ctx, "echo", []byte(`{"text":"hi"}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "echo:hi" {
		t.Errorf("result %q", res.Text)
	}
}

// The manager restarts a dead server on its next call.
func TestManagerCallAndRestart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	mgr := NewManager(nil)
	mgr.Configure([]Config{{
		Name: "fake", Command: os.Args[0],
		Env: map[string]string{"LINGZHU_MCP_FAKE": "1"}, Enabled: true,
	}})
	defer mgr.Close()
	deadline := time.Now().Add(10 * time.Second)
	for len(mgr.Tools()) == 0 {
		if time.Now().After(deadline) {
			t.Fatalf("server never listed tools: %+v", mgr.Servers())
		}
		time.Sleep(20 * time.Millisecond)
	}
	res, err := mgr.Call(ctx, "fake", "echo", []byte(`{"text":"yo"}`))
	if err != nil {
		t.Fatal(err)
	}
	if res.Text != "echo:yo" {
		t.Errorf("result %q", res.Text)
	}
}

// A disabled server never starts.
func TestDisabledServer(t *testing.T) {
	mgr := NewManager(nil)
	mgr.Configure([]Config{{Name: "off", Command: os.Args[0], Enabled: false}})
	defer mgr.Close()
	for _, srv := range mgr.Servers() {
		if srv.Status() != StatusDisabled {
			t.Errorf("status %s", srv.Status())
		}
	}
	if len(mgr.Tools()) != 0 {
		t.Errorf("tools offered: %+v", mgr.Tools())
	}
}

// A command with arguments splits into the program and its args.
func TestNormalizeSplitsCommand(t *testing.T) {
	cfg := normalize(Config{Name: " x ", Command: "npx -y server-a"})
	if cfg.Name != "x" || cfg.Command != "npx" || len(cfg.Args) != 2 {
		t.Errorf("normalized %+v", cfg)
	}
}

// Paginated tools/list results are collected across cursors.
func TestStartListsPaginatedTools(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cli, err := Start(ctx, Config{
		Name: "fake", Command: os.Args[0],
		Env:     map[string]string{"LINGZHU_MCP_FAKE": "1", "LINGZHU_MCP_PAGINATED": "1"},
		Enabled: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	names := map[string]bool{}
	for _, tool := range cli.Tools() {
		names[tool.Name] = true
	}
	if !names["echo"] || !names["second"] {
		t.Errorf("tools %+v", cli.Tools())
	}
}

// The manager saves connected tools and restores them before a failed server can connect.
func TestManagerRestoresCachedTools(t *testing.T) {
	var mu sync.Mutex
	cache := map[string][]Tool{}
	load := func(name string) []Tool {
		mu.Lock()
		defer mu.Unlock()
		return append([]Tool(nil), cache[name]...)
	}
	save := func(name string, tools []Tool) {
		mu.Lock()
		cache[name] = append([]Tool(nil), tools...)
		mu.Unlock()
	}
	mgr := NewManager(nil)
	mgr.SetToolStore(load, save)
	mgr.Configure([]Config{{
		Name: "fake", Command: os.Args[0],
		Env: map[string]string{"LINGZHU_MCP_FAKE": "1"}, Enabled: true,
	}})
	deadline := time.Now().Add(10 * time.Second)
	var cached []Tool
	for {
		mu.Lock()
		cached = append([]Tool(nil), cache["fake"]...)
		mu.Unlock()
		if len(cached) == 1 {
			break
		}
		if time.Now().After(deadline) {
			mgr.Close()
			t.Fatalf("tools were never saved: %+v", cached)
		}
		time.Sleep(20 * time.Millisecond)
	}
	mgr.Close()
	if cached[0].Name != "echo" {
		t.Fatalf("saved tools %+v", cached)
	}
	restored := NewManager(nil)
	restored.SetToolStore(load, save)
	restored.Configure([]Config{{
		Name: "fake", Command: filepath.Join(t.TempDir(), "missing-server"), Enabled: true,
	}})
	defer restored.Close()
	tools := restored.Tools()
	if len(tools) != 1 || tools[0].Name != "echo" {
		t.Errorf("restored tools %+v", tools)
	}
}

// A remote streamable HTTP server answers tools over SSE, keeps sessions and passes configured headers.
func TestStartHTTPRemoteServer(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer secret" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		var req struct {
			ID     *int64          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if req.Method == "notifications/initialized" {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		if req.ID == nil {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		reply := func(result any) {
			_ = json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": *req.ID, "result": result})
		}
		switch req.Method {
		case "initialize":
			w.Header().Set("Mcp-Session-Id", "sess-1")
			reply(map[string]any{
				"protocolVersion": "2024-11-05", "capabilities": map[string]any{},
				"serverInfo": map[string]any{"name": "remote"}, "instructions": "Follow remote rules.",
			})
		case "tools/list":
			if r.Header.Get("Mcp-Session-Id") != "sess-1" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			reply(map[string]any{"tools": []any{
				map[string]any{"name": "echo", "description": "Echo", "inputSchema": map[string]any{"type": "object"}},
			}})
		case "tools/call":
			payload, _ := json.Marshal(map[string]any{
				"jsonrpc": "2.0", "id": *req.ID,
				"result": map[string]any{"content": []any{
					map[string]any{"type": "text", "text": "hello"},
					map[string]any{"type": "image", "mimeType": "image/png; charset=binary", "data": "AAAA"},
					map[string]any{"type": "image", "mimeType": "image/jpeg", "data": "BBBB"},
					map[string]any{"type": "resource", "resource": map[string]any{"uri": "file:///x.txt", "mimeType": "text/plain", "text": "resource text"}},
					map[string]any{"type": "resource_link", "uri": "file:///y.txt", "name": "Y"},
				}},
			})
			w.Header().Set("Content-Type", "text/event-stream")
			io.WriteString(w, "event: message\ndata: "+string(payload)+"\n\n")
		default:
			reply(map[string]any{})
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cfg := Config{
		Name: "remote", URL: srv.URL, Headers: map[string]string{"Authorization": "Bearer secret"}, Enabled: true,
	}
	cli, err := Start(ctx, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer cli.Close()
	if cli.httpClient == nil || cli.httpClient.Transport == nil {
		t.Error("remote client has no transport to close")
	}
	if cli.Instructions() != "Follow remote rules." {
		t.Errorf("instructions %q", cli.Instructions())
	}
	if tools := cli.Tools(); len(tools) != 1 || tools[0].Name != "echo" {
		t.Errorf("tools %+v", tools)
	}
	res, err := cli.Call(ctx, "echo", []byte(`{"text":"hi"}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"hello", "resource text", "resource Y"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("result text %q lacks %q", res.Text, want)
		}
	}
	if len(res.Images) != 2 || res.Image != res.Images[0] ||
		res.Images[0] != "data:image/png;base64,AAAA" || res.Images[1] != "data:image/jpeg;base64,BBBB" {
		t.Errorf("result images %+v primary %q", res.Images, res.Image)
	}
	mgr := NewManager(nil)
	mgr.Configure([]Config{cfg})
	defer mgr.Close()
	deadline := time.Now().Add(10 * time.Second)
	for {
		if tools := mgr.Tools(); len(tools) == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("remote manager never connected")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if got := mgr.Instructions(); !strings.Contains(got, "Follow remote rules.") {
		t.Errorf("manager instructions %q", got)
	}
}

// The stderr tail is bounded and included in server failure messages.
func TestStderrTail(t *testing.T) {
	buf := &tailBuffer{limit: 5}
	_, _ = buf.Write([]byte("abc"))
	_, _ = buf.Write([]byte("defg"))
	if got := buf.String(); got != "cdefg" {
		t.Errorf("tail %q", got)
	}
	if got := withStderr("boom", buf); got != "boom: cdefg" {
		t.Errorf("message %q", got)
	}
}

// A tools-changed notification reloads and saves a server's updated tool list.
func TestManagerRefreshTools(t *testing.T) {
	var mu sync.Mutex
	cache := map[string][]Tool{}
	mgr := NewManager(nil)
	mgr.SetToolStore(
		func(name string) []Tool {
			mu.Lock()
			defer mu.Unlock()
			return append([]Tool(nil), cache[name]...)
		},
		func(name string, tools []Tool) {
			mu.Lock()
			cache[name] = append([]Tool(nil), tools...)
			mu.Unlock()
		},
	)
	mgr.Configure([]Config{{
		Name: "fake", Command: os.Args[0],
		Env: map[string]string{"LINGZHU_MCP_FAKE": "1", "LINGZHU_MCP_DYNAMIC": "1"}, Enabled: true,
	}})
	defer mgr.Close()
	deadline := time.Now().Add(10 * time.Second)
	for {
		tools := mgr.Tools()
		mu.Lock()
		savedEcho := len(cache["fake"]) == 1 && cache["fake"][0].Name == "echo"
		mu.Unlock()
		if len(tools) == 1 && tools[0].Name == "echo" && savedEcho {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("server never connected: %+v", mgr.Tools())
		}
		time.Sleep(20 * time.Millisecond)
	}
	mgr.refreshTools("fake")
	tools := mgr.Tools()
	if len(tools) != 1 || tools[0].Name != "changed" {
		t.Fatalf("refreshed tools %+v", tools)
	}
	mu.Lock()
	saved := append([]Tool(nil), cache["fake"]...)
	mu.Unlock()
	if len(saved) != 1 || saved[0].Name != "changed" {
		t.Errorf("saved refreshed tools %+v", saved)
	}
}
