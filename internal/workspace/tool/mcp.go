package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
	"lingzhu/internal/workspace/mcp"
)

// MCPTool adapts one MCP server tool to the tool interface.
type MCPTool struct {
	manager *mcp.Manager
	server  string
	name    string
	def     agent.ToolDef
}

// MCPToolName is the model-facing name of a server tool.
func MCPToolName(server, name string) string {
	return "mcp__" + sanitize(server) + "__" + sanitize(name)
}

// MCPServerOf reports the server a tool name belongs to, when it is an MCP tool.
func MCPServerOf(name string) (string, string, bool) {
	rest, ok := strings.CutPrefix(name, "mcp__")
	if !ok {
		return "", "", false
	}
	server, tool, ok := strings.Cut(rest, "__")
	if !ok || server == "" || tool == "" {
		return "", "", false
	}
	return server, tool, true
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	return b.String()
}

// NewMCPTool makes the adapter for one server tool.
func NewMCPTool(manager *mcp.Manager, ref mcp.ToolRef) MCPTool {
	schema := ref.Tool.InputSchema
	if len(schema) == 0 || string(schema) == "null" {
		schema = json.RawMessage(`{"type":"object","properties":{}}`)
	}
	desc := strings.TrimSpace(ref.Tool.Description)
	if desc == "" {
		desc = ref.Name
	}
	return MCPTool{
		manager: manager,
		server:  ref.Server,
		name:    ref.Name,
		def: agent.ToolDef{
			Name:        MCPToolName(ref.Server, ref.Name),
			Description: fmt.Sprintf("MCP server %q: %s", ref.Server, desc),
			Parameters:  schema,
		},
	}
}

func (t MCPTool) Name() string { return t.def.Name }

func (t MCPTool) Definition() agent.ToolDef { return t.def }

// Requests asks before running: the user's answer can be remembered for this tool.
func (t MCPTool) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	name := t.Name()
	return []permission.Request{{
		Action:    name,
		Resources: []string{name},
		Save:      []string{name},
	}}, nil
}

func (t MCPTool) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	if t.manager == nil {
		return agent.ToolResult{}, fmt.Errorf("mcp tools are not available")
	}
	res, err := t.manager.Call(ctx, t.server, t.name, input)
	if err != nil {
		return agent.ToolResult{}, err
	}
	out := res.Text
	if res.IsError && !strings.HasPrefix(out, "Error:") {
		out = "Error: " + out
	}
	return agent.ToolResult{Output: out, Image: res.Image, Images: res.Images, Truncated: res.Truncated}, nil
}

// MCPToolDefOf returns the definition for a dynamic MCP tool, or false.
func (r *Runtime) mcpTool(name string) (MCPTool, bool) {
	if r.mcp == nil {
		return MCPTool{}, false
	}
	server, toolName, ok := MCPServerOf(name)
	if !ok {
		return MCPTool{}, false
	}
	for _, ref := range r.mcp.Tools() {
		if ref.Server == server && ref.Name == toolName {
			return NewMCPTool(r.mcp, ref), true
		}
	}
	return MCPTool{}, false
}
