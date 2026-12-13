package tool

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"lingzhu/internal/workspace/mcp"
)

// A server tool gets the prefixed name and asks before running.
func TestMCPToolNaming(t *testing.T) {
	if got := MCPToolName("files", "list_dir"); got != "mcp__files__list_dir" {
		t.Errorf("name %q", got)
	}
	server, tool, ok := MCPServerOf("mcp__files__list_dir")
	if !ok || server != "files" || tool != "list_dir" {
		t.Errorf("parse %q %q %v", server, tool, ok)
	}
	if _, _, ok := MCPServerOf("read"); ok {
		t.Error("a built-in tool parsed as MCP")
	}
	adapter := NewMCPTool(nil, mcp.ToolRef{
		Server: "files",
		Name:   "list_dir",
		Tool:   mcp.Tool{Name: "list_dir", Description: "List", InputSchema: json.RawMessage(`{"type":"object"}`)},
	})
	if adapter.Name() != "mcp__files__list_dir" {
		t.Errorf("adapter name %q", adapter.Name())
	}
	if !strings.Contains(adapter.Definition().Description, "MCP server") {
		t.Errorf("description %q", adapter.Definition().Description)
	}
	requests, err := adapter.Requests([]byte(`{}`), Env{})
	if err != nil || len(requests) != 1 || requests[0].Action != "mcp__files__list_dir" {
		t.Errorf("requests %+v err %v", requests, err)
	}
	if _, err := adapter.Run(context.Background(), []byte(`{}`), Env{}); err == nil || !strings.Contains(err.Error(), "not available") {
		t.Errorf("run without manager: %v", err)
	}
}

// Plan mode never offers MCP tools, whatever the server advertises.
func TestPlanModeHidesMCP(t *testing.T) {
	env := testEnv(t)
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	mgr := mcp.NewManager(nil)
	defer mgr.Close()
	runtime.SetMCP(mgr)
	runtime.SetPlanMode(true)
	for _, def := range runtime.Tools() {
		if strings.HasPrefix(def.Name, "mcp__") {
			t.Errorf("plan mode offers %s", def.Name)
		}
	}
}
