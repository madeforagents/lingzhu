package llm

import (
	"net/http"
	"strings"
	"sync"
)

// The fields a provider may use for a reply's output limit, and none when it rejects both.
const (
	maxOutputTokens = iota
	maxOutputCompletionTokens
	maxOutputNone
)

// compatState is what an endpoint has accepted so far, shared by the clients each turn makes.
type compatState struct {
	noStreamOptions bool
	noReasoning     bool
	maxOutputStyle  int
}

// endpointCompat remembers each endpoint's fallbacks across turns.
var endpointCompat sync.Map

// loadCompat applies what earlier clients learned about this endpoint.
func (c *Client) loadCompat() {
	value, ok := endpointCompat.Load(c.compatKey())
	if !ok {
		return
	}
	state := value.(compatState)
	c.compatMu.Lock()
	c.noStreamOptions = state.noStreamOptions
	c.noReasoning = state.noReasoning
	c.maxOutputStyle = state.maxOutputStyle
	c.compatMu.Unlock()
}

// saveCompat remembers what this client learned about its endpoint.
func (c *Client) saveCompat() {
	c.compatMu.Lock()
	state := compatState{
		noStreamOptions: c.noStreamOptions,
		noReasoning:     c.noReasoning,
		maxOutputStyle:  c.maxOutputStyle,
	}
	c.compatMu.Unlock()
	endpointCompat.Store(c.compatKey(), state)
}

// compatKey names one endpoint and model for the fallback cache.
func (c *Client) compatKey() string {
	return c.ProviderID + "\x00" + c.endpoint() + "\x00" + c.Model
}

// unsupportedField reports whether a failed status complains about one of the given request fields.
func unsupportedField(status int, body string, fields ...string) bool {
	if status != http.StatusBadRequest && status != http.StatusUnprocessableEntity {
		return false
	}
	lower := strings.ToLower(body)
	mentioned := false
	for _, field := range fields {
		if strings.Contains(lower, field) {
			mentioned = true
			break
		}
	}
	if !mentioned {
		return false
	}
	for _, hint := range []string{"unsupported", "not supported", "does not support", "unknown", "unrecognized", "not recognized", "extra", "not permitted", "not allowed", "invalid", "unexpected"} {
		if strings.Contains(lower, hint) {
			return true
		}
	}
	return false
}
