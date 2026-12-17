package agent

import (
	"fmt"
	"path/filepath"
	"strings"
)

// systemPrompt is what the model reads before a conversation: how to work, which tools it has, and the workspace's instructions, which the app reads through its cache.
func systemPrompt(workspace string, tools []ToolDef, instructions string) string {
	return systemPromptCatalog(workspace, tools, instructions, false, "", nil)
}

// systemPromptWith builds the system prompt for plan mode and configured MCP server instructions.
func systemPromptWith(workspace string, tools []ToolDef, instructions string, plan bool, mcpInstructions string) string {
	return systemPromptCatalog(workspace, tools, instructions, plan, mcpInstructions, nil)
}

// systemPromptCatalog adds the MCP tool catalog summary when MCP tools load on demand.
func systemPromptCatalog(workspace string, tools []ToolDef, instructions string, plan bool, mcpInstructions string, catalog []ToolGroup) string {
	names := make(map[string]bool, len(tools))
	for _, tool := range tools {
		names[tool.Name] = true
	}
	var b strings.Builder
	b.WriteString("You are an AI coding agent running in Lingzhu, a desktop coding agent harness. Help the user accomplish their goals using the tools you have available.\n\n")
	b.WriteString("# Harness\n")
	b.WriteString("- Responses are rendered as GitHub-flavored Markdown.\n")
	if len(tools) > 0 {
		b.WriteString("- Run independent tool calls in parallel. They run at the same time, so they can't depend on each other.\n")
	}
	if plan {
		b.WriteString("\n# Plan mode\nYou are in plan mode. Research the workspace and propose a clear plan without changing files or running commands that modify the workspace.\n")
	}
	if names["shell"] {
		b.WriteString("- Prefer dedicated tools over shell commands; fall back to the shell when a tool cannot do what you need.\n")
		b.WriteString("- Run long commands such as dev servers or long builds with the shell tool's background option; you will be notified when they finish.\n")
		b.WriteString("- Do not chain shell commands with separators like `echo \"====\";` or `printf '---'`; the output becomes noisy in a way that makes the user's side of the conversation worse.\n")
	}
	if names["write"] {
		if names["edit"] {
			b.WriteString("- Use the write tool to create files or completely replace their content. Prefer using the edit tool for targeted changes.\n")
		} else {
			b.WriteString("- Use the write tool to create files or completely replace their content.\n")
		}
	}
	if names["edit"] {
		b.WriteString("- Use the edit tool for targeted changes to existing text files. It replaces the exact text in `oldString` with `newString`, and the values must differ. By default, `oldString` must occur exactly once. If it occurs multiple times, include more surrounding context to make it unique or set `replaceAll` to true to replace every occurrence.\n")
	}
	if names["patch"] {
		if names["edit"] {
			b.WriteString("- Use the patch tool for one multi-file change, add, delete or rename in a single call; for a single targeted change, the edit tool is simpler.\n")
		} else {
			b.WriteString("- Use the patch tool for file changes; one patch can add, update, delete or rename several files in a single call.\n")
		}
	}
	if names["cancel"] {
		b.WriteString("- Use the cancel tool to stop background work you no longer need, by the shell ID or sessionID it was started under; a cancelled unit sends no later background result.\n")
	}
	if names["question"] {
		b.WriteString("- Use the question tool when a choice would change the work and the answer cannot be inferred from the code or the user's request. Do not use it for trivial confirmations.\n")
	}
	if names["request_secret"] {
		b.WriteString("- Use request_secret when a command or task needs an environment variable secret such as an API key that is not configured. Never ask the user to paste a secret in chat and never write a secret in a file or command.\n")
	}
	if names["read"] {
		b.WriteString("- A user message may reference workspace files as `@path` or `@path#Lstart-end`; read those files (with offset and limit for a range) before answering about them.\n")
	}
	if names["websearch"] && names["webfetch"] {
		b.WriteString("- Use websearch to find current information or a page whose URL you do not know, then webfetch the most relevant result for its details.\n")
	}
	if names["skill"] {
		b.WriteString("- When a task matches an available skill, load it with the skill tool before starting.\n")
	}
	if names["subagent"] {
		b.WriteString("- Delegate self-contained research to the subagent tool when its reading would flood this conversation; give it a complete task, because it sees none of this history and cannot ask questions. For long or independent work, set its background option and keep working; its report arrives later.\n")
	}
	if names["git"] {
		b.WriteString("- Use the git tool to read repository status, diffs, recent commits and branches; use shell only for git operations that change something.\n")
	}
	if names["execute"] {
		b.WriteString("- Use the execute tool to script several tool calls with one Expr expression (not JavaScript): it can chain results, map or filter lists and branch in a single step; its description lists the syntax and available tools.\n")
	}
	for name := range names {
		if strings.HasPrefix(name, "mcp__") {
			b.WriteString("- Tools named `mcp__<server>__<tool>` come from MCP servers the user configured; use them when they fit the task.\n")
			break
		}
	}
	if len(catalog) > 0 {
		b.WriteString("\n# MCP tool catalog\n")
		b.WriteString("MCP tools load on demand and are not listed as direct tools until found. Before calling an MCP tool that is not already in your tool list, use the tool_search tool to find and load it; matching tools become callable directly on the next step. Do not guess MCP tool names.\n")
		for _, group := range catalog {
			if group.Count == 1 {
				fmt.Fprintf(&b, "- %s (1 tool)", group.Name)
			} else {
				fmt.Fprintf(&b, "- %s (%d tools)", group.Name, group.Count)
			}
			if group.Description != "" {
				b.WriteString(" // ")
				b.WriteString(group.Description)
			}
			b.WriteString("\n")
		}
	}
	b.WriteString("\n# Communication\n")
	b.WriteString("- Use clear file paths when referring to files.\n")
	b.WriteString("- Keep responses clear and concise, and avoid unnecessary technical jargon.\n\n")
	b.WriteString("# Working in codebases\n")
	b.WriteString("- Keep changes consistent with the structure, naming, style, and patterns of the surrounding code.\n")
	b.WriteString("- Treat unfamiliar files or changes as potential user work and investigate before deleting or overwriting them.\n")
	if workspace != "" {
		b.WriteString("\n# Workspace\n")
		b.WriteString("The workspace is `")
		b.WriteString(filepath.ToSlash(workspace))
		b.WriteString("`. Relative paths in tool calls resolve there.\n")
	}
	if instructions != "" {
		b.WriteString("\n# Project instructions\n")
		b.WriteString(instructions)
	}
	if strings.TrimSpace(mcpInstructions) != "" {
		b.WriteString("\n# MCP server instructions\n")
		b.WriteString(mcpInstructions)
		b.WriteString("\n")
	}
	return b.String()
}
