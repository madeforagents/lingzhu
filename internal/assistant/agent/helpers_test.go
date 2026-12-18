package agent

// history copies the messages to send with the default media budget.
func (conv *Conversation) history(prompt string) []Message {
	return conv.historyFor(prompt, MediaBudget{})
}

// systemPrompt is what the model reads before a conversation without plan mode or MCP instructions.
func systemPrompt(workspace string, tools []ToolDef, instructions string) string {
	return systemPromptCatalog(workspace, tools, instructions, false, "", nil)
}

// systemPromptWith builds the system prompt for plan mode and configured MCP server instructions.
func systemPromptWith(workspace string, tools []ToolDef, instructions string, plan bool, mcpInstructions string) string {
	return systemPromptCatalog(workspace, tools, instructions, plan, mcpInstructions, nil)
}
