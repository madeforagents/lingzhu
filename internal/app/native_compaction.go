package app

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/llm"
	"lingzhu/internal/assistant/provider"
)

// nativeCompactionClient is the Responses client for conv's model when it can compact natively.
func (a *App) nativeCompactionClient(conv *agent.Conversation) *llm.ResponsesClient {
	ref := a.modelRef(conv)
	if ref.Provider == "" || ref.Model == "" || !strings.HasPrefix(ref.Model, "gpt-5") {
		return nil
	}
	cfg, ok := a.providerByID(ref.Provider)
	if !ok || cfg.Preset != provider.OpenAI {
		return nil
	}
	key := ref.Provider + "/" + ref.Model
	a.nativeMu.Lock()
	unsupported := a.nativeUnsupported[key]
	a.nativeMu.Unlock()
	if unsupported {
		return nil
	}
	client := llm.NewResponses(cfg, ref.Model, a.keys[ref.Provider])
	if conv != nil {
		client.Headers = cfg.Headers(conv.SessionID)
		client.ReasoningEffort = a.reasoningEffort(conv)
	}
	_, maxOutput := a.modelLimits(conv)
	client.MaxOutput = maxOutput
	return client
}

// nativeCompactorFor is the native compactor for conv's model, or nil when it has none.
func (a *App) nativeCompactorFor(conv *agent.Conversation) agent.NativeCompactor {
	client := a.nativeCompactionClient(conv)
	if client == nil {
		return nil
	}
	ref := a.modelRef(conv)
	return &nativeCompactor{app: a, client: client, key: ref.Provider + "/" + ref.Model}
}

// markNativeUnsupported forgets one provider and model pair's native compaction.
func (a *App) markNativeUnsupported(key string) {
	a.nativeMu.Lock()
	defer a.nativeMu.Unlock()
	if a.nativeUnsupported == nil {
		a.nativeUnsupported = map[string]bool{}
	}
	a.nativeUnsupported[key] = true
}

// nativeCompactor forwards to a Responses client and remembers refusals.
type nativeCompactor struct {
	app    *App
	client *llm.ResponsesClient
	key    string
}

// CompactNative compacts on the provider, remembering a refusal for the rest of the run.
func (n *nativeCompactor) CompactNative(ctx context.Context, messages []agent.Message, tools []agent.ToolDef, keepTokens int) ([]json.RawMessage, *agent.TokenUsage, error) {
	window, usage, err := n.client.CompactNative(ctx, messages, tools, keepTokens)
	if err != nil && nativeRefused(err) {
		n.app.markNativeUnsupported(n.key)
	}
	return window, usage, err
}

// nativeRefused reports whether an error says the provider will not compact natively.
func nativeRefused(err error) bool {
	modelErr, ok := errors.AsType[*llm.Error](err)
	if !ok {
		return false
	}
	switch modelErr.Kind {
	case llm.ErrServer:
		return true
	case llm.ErrStatus:
		switch modelErr.StatusCode {
		case http.StatusBadRequest, http.StatusNotFound, http.StatusMethodNotAllowed, http.StatusUnprocessableEntity:
			return true
		}
	}
	return false
}
