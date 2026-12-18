package tool

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/workspace/mcp"
)

// newCatalogMCPManager starts a remote MCP server named github exposing tools.
func newCatalogMCPManager(t *testing.T, tools []map[string]any) *mcp.Manager {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			ID     *int64          `json:"id"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			w.WriteHeader(http.StatusBadRequest)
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
			reply(map[string]any{
				"protocolVersion": "2024-11-05", "capabilities": map[string]any{},
				"serverInfo": map[string]any{"name": "github"},
			})
		case "tools/list":
			reply(map[string]any{"tools": tools})
		case "tools/call":
			var params struct {
				Name string `json:"name"`
			}
			_ = json.Unmarshal(req.Params, &params)
			reply(map[string]any{"content": []any{map[string]any{"type": "text", "text": "called " + params.Name}}})
		default:
			reply(map[string]any{})
		}
	}))
	t.Cleanup(server.Close)
	manager := mcp.NewManager(nil)
	t.Cleanup(manager.Close)
	manager.Configure([]mcp.Config{{Name: "github", URL: server.URL, Enabled: true}})
	deadline := time.Now().Add(10 * time.Second)
	for len(manager.Tools()) < len(tools) {
		if time.Now().After(deadline) {
			t.Fatalf("mcp server never connected: %+v", manager.Tools())
		}
		time.Sleep(10 * time.Millisecond)
	}
	return manager
}

func catalogTestTools() []map[string]any {
	return []map[string]any{
		{
			"name": "list_issues", "description": "List repository issues with labels and state",
			"inputSchema": map[string]any{
				"type": "object", "properties": map[string]any{
					"repo": map[string]any{"type": "string"}, "state": map[string]any{"type": "string"},
				},
			},
		},
		{
			"name": "create_issue", "description": "Create a new issue in a repository",
			"inputSchema": map[string]any{
				"type": "object", "properties": map[string]any{"title": map[string]any{"type": "string"}},
			},
		},
		{
			"name": "echo", "description": "Echo text back",
			"inputSchema": map[string]any{
				"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}},
			},
		},
	}
}

func toolNames(defs []agent.ToolDef) map[string]bool {
	names := make(map[string]bool, len(defs))
	for _, def := range defs {
		names[def.Name] = true
	}
	return names
}

// MCP tools stay out of the direct tool list; search inside execute loads them.
func TestMCPCatalogLoadsToolsOnDemand(t *testing.T) {
	env := testEnv(t)
	manager := newCatalogMCPManager(t, catalogTestTools())
	var asked []string
	runtime := NewRuntime(env.Workspace, env.SessionID, func(_ context.Context, req permission.Request) error {
		asked = append(asked, req.Action)
		return nil
	})
	runtime.SetMCP(manager)

	names := toolNames(runtime.Tools())
	if names["tool_search"] {
		t.Fatal("tool_search offered as a direct tool")
	}
	if !names["execute"] {
		t.Fatal("execute missing when MCP tools exist")
	}
	for name := range names {
		if strings.HasPrefix(name, "mcp__") {
			t.Errorf("MCP tool offered before loading: %s", name)
		}
	}
	catalog := runtime.Catalog()
	if len(catalog.Groups) != 1 || catalog.Groups[0].Name != "github" || catalog.Groups[0].Count != 3 {
		t.Fatalf("catalog groups %+v", catalog.Groups)
	}
	if len(catalog.Digests) != 3 || catalog.Digests["mcp__github__list_issues"] == "" {
		t.Fatalf("catalog digests %+v", catalog.Digests)
	}

	ctx := context.Background()
	if _, err := runtime.Execute(ctx, agent.ToolCall{
		ID: "call_direct", Name: "mcp__github__create_issue", Arguments: `{"title":"x"}`,
	}); err == nil || !strings.Contains(err.Error(), "not loaded") || !strings.Contains(err.Error(), "search inside execute") {
		t.Fatalf("unloaded MCP tool error %v", err)
	}
	if _, err := runtime.Execute(ctx, agent.ToolCall{
		ID: "call_search_direct", Name: "tool_search", Arguments: `{"query":"list"}`,
	}); err == nil || !strings.Contains(err.Error(), "search inside execute") {
		t.Fatalf("direct tool_search error %v", err)
	}
	if len(asked) != 0 {
		t.Fatalf("unloaded MCP tool asked permission: %v", asked)
	}

	searched, err := runExecuteCode(t, runtime, `search({query: "list", limit: 1})`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(searched.Output, "mcp__github__list_issues") || !strings.Contains(searched.Output, `call("mcp__github__list_issues"`) {
		t.Errorf("search output %q", searched.Output)
	}
	if len(asked) != 0 {
		t.Errorf("search asked permission: %v", asked)
	}
	names = toolNames(runtime.Tools())
	if names["mcp__github__list_issues"] || names["mcp__github__create_issue"] {
		t.Errorf("MCP tools offered as direct tools after loading: %v", names)
	}

	called, err := runExecuteCode(t, runtime, `tools.mcp__github__list_issues({repo: "x"})`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(called.Output, "called list_issues") {
		t.Errorf("MCP call output %q", called.Output)
	}
	if !slices.Contains(asked, "mcp__github__list_issues") {
		t.Errorf("MCP call permissions %v", asked)
	}

	listed, err := runExecuteCode(t, runtime, `let s = search("echo"); let c = call("mcp__github__echo", {text: "hi"}); {found: s, ok: c.ok, output: c.output}`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(listed.Output, "mcp__github__echo") || !strings.Contains(listed.Output, "called echo") {
		t.Errorf("same-script search and call output %q", listed.Output)
	}
	if got := runtime.ActiveTools(); !slices.Equal(got, []string{"mcp__github__echo", "mcp__github__list_issues"}) {
		t.Errorf("active tools %v", got)
	}

	runtime.SetActiveTools([]string{"mcp__github__create_issue"})
	names = toolNames(runtime.Tools())
	if names["mcp__github__list_issues"] || names["mcp__github__create_issue"] {
		t.Errorf("MCP tools offered as direct tools after SetActiveTools: %v", names)
	}
	for _, def := range runtime.Tools() {
		if def.Name == "execute" && !strings.Contains(def.Description, "tools.mcp__github__create_issue(") {
			t.Errorf("execute catalog lacks the seeded MCP tool:\n%s", def.Description)
		}
	}
	if got := runtime.ActiveTools(); !slices.Equal(got, []string{"mcp__github__create_issue"}) {
		t.Errorf("active tools after reset %v", got)
	}
}

// Plan mode hides the MCP catalog and refuses search.
func TestPlanModeHidesMCPCatalog(t *testing.T) {
	env := testEnv(t)
	manager := newCatalogMCPManager(t, catalogTestTools())
	runtime := NewRuntime(env.Workspace, env.SessionID, nil)
	runtime.SetMCP(manager)
	runtime.SetPlanMode(true)
	names := toolNames(runtime.Tools())
	if names["tool_search"] {
		t.Error("plan mode offers tool_search")
	}
	for name := range names {
		if strings.HasPrefix(name, "mcp__") {
			t.Errorf("plan mode offers %s", name)
		}
	}
	if snapshot := runtime.Catalog(); snapshot.Digests != nil || len(snapshot.Groups) != 0 {
		t.Errorf("plan catalog %+v", snapshot)
	}
	if _, err := runtime.Execute(context.Background(), agent.ToolCall{Name: "tool_search", Arguments: `{}`}); err == nil || !strings.Contains(err.Error(), "search inside execute") {
		t.Errorf("plan tool_search error %v", err)
	}
	scripted, err := runExecuteCode(t, runtime, `search("echo")`)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(scripted.Output, "error:") {
		t.Errorf("plan search output %q", scripted.Output)
	}
}

// Search matches names, servers, descriptions and parameters, and keeps a stable order.
func TestSearchCatalog(t *testing.T) {
	entries := []catalogEntry{
		{
			server: "github", name: "list_issues", description: "List issues",
			def: agent.ToolDef{
				Name: "mcp__github__list_issues", Description: `MCP server "github": List issues`,
				Parameters: json.RawMessage(`{"type":"object","properties":{"repo":{"type":"string"}}}`),
			},
		},
		{
			server: "files", name: "read_file", description: "Read a file",
			def: agent.ToolDef{
				Name: "mcp__files__read_file", Description: `MCP server "files": Read a file`,
				Parameters: json.RawMessage(`{"type":"object","properties":{"path":{"type":"string"}}}`),
			},
		},
	}
	if got := searchCatalog(entries, "issues", ""); len(got) != 1 || got[0].name != "list_issues" {
		t.Errorf("issue matches %+v", got)
	}
	if got := searchCatalog(entries, "repo", ""); len(got) != 1 || got[0].name != "list_issues" {
		t.Errorf("parameter matches %+v", got)
	}
	if got := searchCatalog(entries, "", "files"); len(got) != 1 || got[0].name != "read_file" {
		t.Errorf("server filter %+v", got)
	}
	if got := searchCatalog(entries, "", ""); len(got) != 2 {
		t.Errorf("empty query matches %+v", got)
	}
	if got := searchCatalog(entries, "nothing-like-this", ""); len(got) != 0 {
		t.Errorf("unexpected matches %+v", got)
	}
}
