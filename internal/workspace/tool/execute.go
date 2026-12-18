package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/expr-lang/expr"
	"github.com/expr-lang/expr/vm"

	"lingzhu/internal/assistant/agent"
)

const (
	maxExecuteCodeBytes     = 32 * 1024
	maxExecuteNodes         = 10_000
	maxExecuteMemory        = 64 << 20
	maxExecuteToolCalls     = 50
	maxExecuteParallelCalls = 20
)

// executeTimeout bounds one execute call, including its nested tool calls.
var executeTimeout = 2 * time.Minute

type executeInput struct {
	Code string `json:"code"`
}

// executeBlocked are tools an execute expression cannot call: recursive or interactive tools. MCP discovery is the search host function instead.
var executeBlocked = map[string]bool{"execute": true, "question": true, "subagent": true, "request_secret": true}

// executeCall records one nested tool call an expression made.
type executeCall struct {
	index     int
	tool      string
	args      string
	status    string
	errText   string
	diff      string
	images    []string
	truncated bool
}

// executeRun holds the state one execute expression shares across its nested calls.
type executeRun struct {
	runtime  *Runtime
	env      Env
	ctx      context.Context
	callID   string
	allowed  map[string]bool
	throttle *progressThrottle
	mu       sync.Mutex
	calls    []*executeCall
	used     int
	expired  bool
}

// executeDefinition describes the execute tool and embeds the catalog of tools it can call.
func executeDefinition(catalog []agent.ToolDef, mcpSearch bool) agent.ToolDef {
	var b strings.Builder
	b.WriteString("Run one Expr expression (not JavaScript) to call tools and combine their results in a single step. The final expression is the result: no `return`, `await`, `try/catch`, user-defined functions or loops. Use `let name = ...; ...`, `if ... { ... } else { ... }`, `map/filter/reduce/len/split/fromJSON/toJSON` and predicates like `map(items, {tools.read({path: #})})`. `tools.<name>({...})` returns a tool's text output and stops the script on failure; `call(\"name\", {...})` returns {ok, output, error} instead; `parallel([{tool: \"name\", input: {...}}, ...])` runs calls at once and returns their {ok, output, error} results in order. Calls share the normal permission checks and are not undone if a later step fails. Scripts run up to ")
	fmt.Fprintf(&b, "%s and %d tool calls.", executeTimeout, maxExecuteToolCalls)
	if mcpSearch {
		b.WriteString(" `search(\"words\")` or `search({query: \"words\", server: \"name\"})` finds MCP tools by name, server, description or parameters, loads the matches and lists how to call them; a found tool can then be called with `call(\"mcp__server__tool\", {...})` in this or a later script. MCP tools are not direct tools; do not guess their names.")
	}
	for _, def := range catalog {
		if strings.HasPrefix(def.Name, "opencode_") {
			b.WriteString(" Tools named `opencode_session_*` and `opencode_models` manage Lingzhu sessions and are callable only inside execute.")
			break
		}
	}
	b.WriteString("\n\nTools available inside execute:")
	if len(catalog) == 0 {
		b.WriteString("\n- none")
	}
	for _, def := range catalog {
		fmt.Fprintf(&b, "\n- %s", executeSignature(def))
		if desc := catalogFirstLine(def.Description); desc != "" {
			fmt.Fprintf(&b, " // %s", clipRunes(desc, 120))
		}
	}
	return definition("execute", b.String(), `{"type":"object","properties":{"code":{"type":"string","description":"One Expr expression; its final expression is the result. Do not wrap it in code fences or JSON."}},"required":["code"]}`)
}

// executeSignature renders one tool's JSON schema as an Expr call signature.
func executeSignature(def agent.ToolDef) string {
	args := executeCallArgs(def)
	if isExprIdent(def.Name) {
		return "tools." + def.Name + "(" + args + ") -> string"
	}
	return fmt.Sprintf("call(%q, %s) -> string", def.Name, args)
}

// executeCallArgs renders one tool's arguments as an Expr object literal.
func executeCallArgs(def agent.ToolDef) string {
	props, required := executeSchemaProps(def.Parameters)
	parts := make([]string, 0, len(props))
	for _, prop := range props {
		optional := ""
		if !required[prop.name] {
			optional = "?"
		}
		parts = append(parts, prop.name+optional+": "+prop.typ)
	}
	if len(parts) == 0 {
		return "{}"
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// executeProp is one rendered schema property in signature order.
type executeProp struct {
	name string
	typ  string
}

// executeSchemaProps reads an object schema's properties in order and its required names.
func executeSchemaProps(schema json.RawMessage) ([]executeProp, map[string]bool) {
	var doc struct {
		Properties json.RawMessage `json:"properties"`
		Required   []string        `json:"required"`
	}
	required := map[string]bool{}
	if json.Unmarshal(schema, &doc) != nil || len(doc.Properties) == 0 {
		return nil, required
	}
	for _, name := range doc.Required {
		required[name] = true
	}
	dec := json.NewDecoder(bytes.NewReader(doc.Properties))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return nil, required
	}
	var props []executeProp
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		name, ok := tok.(string)
		if !ok {
			break
		}
		var raw json.RawMessage
		if dec.Decode(&raw) != nil {
			break
		}
		props = append(props, executeProp{name: name, typ: executeSchemaType(raw)})
	}
	return props, required
}

// executeSchemaType renders one JSON schema property as a short Expr type.
func executeSchemaType(raw json.RawMessage) string {
	var prop struct {
		Type       any               `json:"type"`
		Enum       []any             `json:"enum"`
		Items      json.RawMessage   `json:"items"`
		Properties json.RawMessage   `json:"properties"`
		OneOf      []json.RawMessage `json:"oneOf"`
		AnyOf      []json.RawMessage `json:"anyOf"`
	}
	if json.Unmarshal(raw, &prop) != nil {
		return "any"
	}
	if len(prop.Enum) > 0 {
		values := make([]string, 0, len(prop.Enum))
		for _, value := range prop.Enum {
			if text, ok := value.(string); ok {
				values = append(values, fmt.Sprintf("%q", text))
			} else {
				values = append(values, fmt.Sprint(value))
			}
		}
		return strings.Join(values, "|")
	}
	switch kind := prop.Type.(type) {
	case string:
		return executeSchemaKind(kind, prop.Items)
	case []any:
		for _, item := range kind {
			if text, ok := item.(string); ok && text != "null" {
				return executeSchemaKind(text, prop.Items) + "?"
			}
		}
	}
	if len(prop.OneOf) > 0 || len(prop.AnyOf) > 0 || len(prop.Properties) > 0 {
		return "object"
	}
	if len(prop.Items) > 0 {
		return "[]any"
	}
	return "any"
}

// executeSchemaKind maps a JSON schema type name to its short Expr type.
func executeSchemaKind(kind string, items json.RawMessage) string {
	switch kind {
	case "integer":
		return "int"
	case "number":
		return "float"
	case "boolean":
		return "bool"
	case "array":
		if len(items) > 0 {
			return "[]" + executeSchemaType(items)
		}
		return "[]any"
	case "object":
		return "object"
	default:
		return kind
	}
}

// isExprIdent reports whether name can be used as a tools.<name> field in Expr.
func isExprIdent(name string) bool {
	if name == "" {
		return false
	}
	for i, r := range name {
		switch {
		case r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z':
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

// executeCatalog lists the tools an execute expression may call, in offer order.
func (r *Runtime) executeCatalog() []agent.ToolDef {
	out := make([]agent.ToolDef, 0, len(r.tools))
	for _, item := range r.tools {
		if !r.offers(item) || executeBlocked[item.Name()] {
			continue
		}
		out = append(out, item.Definition())
	}
	for _, item := range r.codemodeTools() {
		if !r.hidden[item.Name()] {
			out = append(out, item.Definition())
		}
	}
	if r.mcp != nil && !r.plan {
		active := r.activeSnapshot()
		for _, entry := range r.mcpCatalog() {
			if active[entry.def.Name] && !executeBlocked[entry.def.Name] {
				out = append(out, entry.def)
			}
		}
	}
	return out
}

// executeExpr compiles and runs one Expr program for an execute tool call.
func (r *Runtime) executeExpr(parent context.Context, call agent.ToolCall) (agent.ToolResult, error) {
	if r.hidden["execute"] {
		return agent.ToolResult{}, errors.New("the execute tool is not available")
	}
	var in executeInput
	if err := decode(json.RawMessage(call.Arguments), &in); err != nil {
		return agent.ToolResult{}, err
	}
	code := strings.TrimSpace(in.Code)
	if code == "" {
		return agent.ToolResult{}, errors.New("code must not be empty")
	}
	if len(code) > maxExecuteCodeBytes {
		return agent.ToolResult{}, fmt.Errorf("code must be at most %d bytes", maxExecuteCodeBytes)
	}
	defs := r.executeCatalog()
	allowed := make(map[string]bool, len(defs))
	for _, def := range defs {
		allowed[def.Name] = true
	}
	runCtx, cancel := context.WithTimeout(parent, executeTimeout)
	defer cancel()
	run := &executeRun{
		runtime:  r,
		env:      r.envFor(call.ID),
		ctx:      runCtx,
		callID:   call.ID,
		allowed:  allowed,
		throttle: newProgressThrottle(runCtx),
	}
	env := run.envMap(defs)
	program, err := expr.Compile(code, expr.Env(env), expr.MaxNodes(maxExecuteNodes))
	if err != nil {
		return run.finishError(fmt.Errorf("compile error: %w", err)), nil
	}
	type outcome struct {
		value any
		err   error
	}
	done := make(chan outcome, 1)
	go func() {
		engine := vm.VM{MemoryBudget: maxExecuteMemory}
		value, err := engine.Run(program, env)
		done <- outcome{value: value, err: err}
	}()
	select {
	case <-runCtx.Done():
		run.stop()
		if err := parent.Err(); err != nil {
			return run.finishError(err), err
		}
		return run.finishError(fmt.Errorf("execution timed out after %s", executeTimeout)), nil
	case out := <-done:
		if out.err != nil {
			if err := parent.Err(); err != nil {
				return run.finishError(err), err
			}
			if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
				return run.finishError(fmt.Errorf("execution timed out after %s", executeTimeout)), nil
			}
			return run.finishError(out.err), nil
		}
		return run.finishValue(out.value), nil
	}
}

// envMap builds the Expr environment exposing tools, call and parallel.
func (run *executeRun) envMap(defs []agent.ToolDef) map[string]any {
	tools := make(map[string]any, len(defs))
	for _, def := range defs {
		name := def.Name
		if !isExprIdent(name) {
			continue
		}
		tools[name] = func(args map[string]any) (any, error) {
			result, err := run.invoke(name, args)
			if err != nil {
				return nil, err
			}
			return result.Output, nil
		}
	}
	env := map[string]any{
		"tools": tools,
		"call": func(name string, args map[string]any) (any, error) {
			return run.callEnvelope(name, args), nil
		},
		"parallel": func(items any) (any, error) {
			return run.parallel(items)
		},
	}
	if run.runtime.hasMCPTools() {
		search := func(args any) (any, error) { return run.search(args) }
		env["search"] = search
		tools["search"] = search
	}
	return env
}

// search finds and loads MCP tools for this script and lists their call signatures.
func (run *executeRun) search(args any) (any, error) {
	in, err := searchInput(args)
	if err != nil {
		return nil, err
	}
	entry, err := run.beginSearch(in)
	if err != nil {
		return nil, err
	}
	text, loaded, err := run.runtime.searchMCPTools(in)
	if err == nil && len(loaded) > 0 {
		run.mu.Lock()
		for _, name := range loaded {
			run.allowed[name] = true
		}
		run.mu.Unlock()
	}
	run.end(entry, agent.ToolResult{Output: text}, err)
	if err != nil {
		return nil, err
	}
	return text, nil
}

// beginSearch counts one search call and records it as running.
func (run *executeRun) beginSearch(in toolSearchInput) (*executeCall, error) {
	run.mu.Lock()
	if run.expired {
		run.mu.Unlock()
		return nil, errors.New("execution stopped")
	}
	if err := run.ctx.Err(); err != nil {
		run.mu.Unlock()
		return nil, err
	}
	if run.used >= maxExecuteToolCalls {
		run.mu.Unlock()
		return nil, fmt.Errorf("execute reached the %d tool call limit", maxExecuteToolCalls)
	}
	run.used++
	data, _ := json.Marshal(in)
	entry := &executeCall{index: len(run.calls) + 1, tool: "search", args: clipRunes(string(data), 200), status: "running"}
	run.calls = append(run.calls, entry)
	progress := run.callLogLocked()
	run.mu.Unlock()
	run.report(progress)
	return entry, nil
}

// searchInput reads search's one argument: a query string or an options object.
func searchInput(args any) (toolSearchInput, error) {
	switch value := args.(type) {
	case nil:
		return toolSearchInput{}, nil
	case string:
		return toolSearchInput{Query: value}, nil
	case map[string]any:
		var in toolSearchInput
		if raw, ok := value["query"]; ok {
			query, ok := raw.(string)
			if !ok {
				return in, fmt.Errorf("search query must be a string")
			}
			in.Query = query
		}
		if raw, ok := value["server"]; ok {
			server, ok := raw.(string)
			if !ok {
				return in, fmt.Errorf("search server must be a string")
			}
			in.Server = server
		}
		if raw, ok := value["limit"]; ok {
			limit, err := searchNumber(raw)
			if err != nil {
				return in, fmt.Errorf("search limit must be a number")
			}
			in.Limit = limit
		}
		if raw, ok := value["offset"]; ok {
			offset, err := searchNumber(raw)
			if err != nil {
				return in, fmt.Errorf("search offset must be a number")
			}
			in.Offset = offset
		}
		return in, nil
	default:
		return toolSearchInput{}, fmt.Errorf("search takes a query string or an options object")
	}
}

// searchNumber reads one integer option from a search call.
func searchNumber(value any) (int, error) {
	switch number := value.(type) {
	case int:
		return number, nil
	case int64:
		return int(number), nil
	case float64:
		return int(number), nil
	case json.Number:
		parsed, err := number.Int64()
		return int(parsed), err
	default:
		return 0, fmt.Errorf("not a number")
	}
}

// callEnvelope runs one nested tool call and reports success or failure as data.
func (run *executeRun) callEnvelope(name string, args map[string]any) map[string]any {
	result, err := run.invoke(name, args)
	if err != nil {
		return map[string]any{"ok": false, "output": "", "error": err.Error()}
	}
	return map[string]any{"ok": true, "output": result.Output, "error": ""}
}

// parallel runs an array of {tool, input} calls at once and returns their envelopes in order.
func (run *executeRun) parallel(items any) (any, error) {
	list, ok := items.([]any)
	if !ok {
		return nil, errors.New("parallel expects an array of {tool, input} calls")
	}
	if len(list) > maxExecuteParallelCalls {
		return nil, fmt.Errorf("parallel accepts at most %d calls", maxExecuteParallelCalls)
	}
	out := make([]any, len(list))
	var wg sync.WaitGroup
	for i, item := range list {
		entry, ok := item.(map[string]any)
		if !ok {
			out[i] = map[string]any{"ok": false, "output": "", "error": "each parallel call must be an object with tool and input"}
			continue
		}
		name, _ := entry["tool"].(string)
		if name == "" {
			name, _ = entry["name"].(string)
		}
		name = strings.TrimSpace(name)
		if name == "" {
			out[i] = map[string]any{"ok": false, "output": "", "error": "tool name must not be empty"}
			continue
		}
		args := map[string]any{}
		switch value := entry["input"].(type) {
		case nil:
		case map[string]any:
			args = value
		default:
			out[i] = map[string]any{"ok": false, "output": "", "error": "input must be an object"}
			continue
		}
		wg.Add(1)
		go func(i int, name string, args map[string]any) {
			defer wg.Done()
			out[i] = run.callEnvelope(name, args)
		}(i, name, args)
	}
	wg.Wait()
	return out, nil
}

// invoke checks the call against limits, runs it through the runtime and records its result.
func (run *executeRun) invoke(name string, args map[string]any) (agent.ToolResult, error) {
	name = strings.TrimSpace(name)
	if args == nil {
		args = map[string]any{}
	}
	data, err := json.Marshal(args)
	if err != nil {
		return agent.ToolResult{}, fmt.Errorf("invalid arguments for %s: %w", name, err)
	}
	entry, err := run.begin(name, string(data))
	if err != nil {
		return agent.ToolResult{}, err
	}
	result, callErr := run.runtime.runCall(run.ctx, agent.ToolCall{ID: run.callID, Name: name, Arguments: string(data)}, run.env)
	run.end(entry, result, callErr)
	return result, callErr
}

// begin validates one nested call, counts it and records it as running.
func (run *executeRun) begin(name, arguments string) (*executeCall, error) {
	run.mu.Lock()
	if run.expired {
		run.mu.Unlock()
		return nil, errors.New("execution stopped")
	}
	if err := run.ctx.Err(); err != nil {
		run.mu.Unlock()
		return nil, err
	}
	if executeBlocked[name] {
		run.mu.Unlock()
		return nil, fmt.Errorf("the %s tool cannot run inside execute", name)
	}
	if !run.allowed[name] {
		run.mu.Unlock()
		if run.runtime.plan && planDenied[name] {
			return nil, fmt.Errorf("the %s tool is not available in plan mode", name)
		}
		if run.runtime.hidden[name] {
			return nil, fmt.Errorf("the %s tool is not available", name)
		}
		return nil, fmt.Errorf("unknown tool %q", name)
	}
	if run.used >= maxExecuteToolCalls {
		run.mu.Unlock()
		return nil, fmt.Errorf("execute reached the %d tool call limit", maxExecuteToolCalls)
	}
	run.used++
	entry := &executeCall{index: len(run.calls) + 1, tool: name, args: clipRunes(arguments, 200), status: "running"}
	run.calls = append(run.calls, entry)
	progress := run.callLogLocked()
	run.mu.Unlock()
	run.report(progress)
	return entry, nil
}

// end records how one nested call settled and reports progress.
func (run *executeRun) end(entry *executeCall, result agent.ToolResult, err error) {
	run.mu.Lock()
	if err != nil {
		entry.status = "error"
		entry.errText = clipRunes(err.Error(), 300)
	} else {
		entry.status = "ok"
	}
	entry.diff = result.Diff
	entry.truncated = result.Truncated
	if len(result.Images) > 0 {
		entry.images = append([]string(nil), result.Images...)
	} else if result.Image != "" {
		entry.images = []string{result.Image}
	}
	progress := run.callLogLocked()
	run.mu.Unlock()
	run.report(progress)
}

// stop marks the run so no nested call can start after a timeout or cancellation.
func (run *executeRun) stop() {
	run.mu.Lock()
	run.expired = true
	run.mu.Unlock()
}

// report sends progress text at most once per throttle interval.
func (run *executeRun) report(text string) {
	if text == "" {
		return
	}
	run.throttle.report(func() string { return text })
}

// callLogLocked renders the current calls; the caller holds run.mu.
func (run *executeRun) callLogLocked() string {
	if len(run.calls) == 0 {
		return ""
	}
	var b strings.Builder
	for _, call := range run.calls {
		fmt.Fprintf(&b, "[%d] %s %s: %s", call.index, call.tool, call.args, call.status)
		if call.status == "error" && call.errText != "" {
			fmt.Fprintf(&b, ": %s", strings.ReplaceAll(call.errText, "\n", " "))
		}
		b.WriteByte('\n')
	}
	return strings.TrimRight(b.String(), "\n")
}

// snapshot copies the calls, diffs, images and truncation state under the lock.
func (run *executeRun) snapshot() ([]executeCall, []string, []string, bool) {
	run.mu.Lock()
	defer run.mu.Unlock()
	calls := make([]executeCall, 0, len(run.calls))
	var diffs, images []string
	truncated := false
	for _, call := range run.calls {
		calls = append(calls, *call)
		if call.diff != "" {
			diffs = append(diffs, call.diff)
		}
		images = append(images, call.images...)
		if call.truncated {
			truncated = true
		}
	}
	return calls, diffs, images, truncated
}

// finishValue formats a successful expression's value and call log as a tool result.
func (run *executeRun) finishValue(value any) agent.ToolResult {
	calls, diffs, images, truncated := run.snapshot()
	output := appendExecuteCallLog(formatExecuteValue(value), calls)
	return run.runtime.clip(executeResult(output, diffs, images, truncated))
}

// finishError formats a failed expression, its call log and any changes it made as a tool result.
func (run *executeRun) finishError(err error) agent.ToolResult {
	calls, diffs, images, truncated := run.snapshot()
	output := "error: " + err.Error()
	completed := 0
	for _, call := range calls {
		if call.status == "ok" {
			completed++
		}
	}
	if completed > 0 {
		output += fmt.Sprintf("\n\n%d tool call(s) completed before the error; a failed script doesn't undo them.", completed)
	}
	return run.runtime.clip(executeResult(appendExecuteCallLog(output, calls), diffs, images, truncated))
}

// executeResult builds a tool result from the output, diffs and images.
func executeResult(output string, diffs, images []string, truncated bool) agent.ToolResult {
	result := agent.ToolResult{
		Output:    output,
		Diff:      strings.Join(diffs, "\n"),
		Truncated: truncated,
	}
	if len(images) > 0 {
		result.Image = images[0]
		result.Images = images
	}
	return result
}

// formatExecuteValue renders an Expr value: strings as they are, other values as compact JSON.
func formatExecuteValue(value any) string {
	switch v := value.(type) {
	case nil:
		return "null"
	case string:
		return v
	default:
		data, err := json.Marshal(v)
		if err != nil {
			return fmt.Sprint(v)
		}
		return string(data)
	}
}

// appendExecuteCallLog adds the nested call log to an output.
func appendExecuteCallLog(output string, calls []executeCall) string {
	if len(calls) == 0 {
		return output
	}
	var b strings.Builder
	if output != "" {
		b.WriteString(output)
		b.WriteString("\n\n")
	}
	b.WriteString("Tool calls:")
	for _, call := range calls {
		fmt.Fprintf(&b, "\n[%d] %s %s: %s", call.index, call.tool, call.args, call.status)
		if call.errText != "" {
			fmt.Fprintf(&b, ": %s", strings.ReplaceAll(call.errText, "\n", " "))
		}
	}
	return b.String()
}
