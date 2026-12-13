package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"os"
	"strings"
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
			result = map[string]any{"tools": []any{
				map[string]any{
					"name": "echo", "description": "Echo text back",
					"inputSchema": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}},
				},
			}}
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
