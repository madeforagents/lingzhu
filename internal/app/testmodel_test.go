package app

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"lingzhu/internal/provider"
)

// testReply is what the model in tests streams back.
const testReply = "test reply"

// newTestApp returns an app whose configured provider is a local test server
// that streams testReply.
func newTestApp(t *testing.T) *App {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		io.WriteString(w, `data: {"choices":[{"delta":{"content":"`+testReply+`"}}]}`+"\n\n")
		io.WriteString(w, "data: [DONE]\n\n")
	}))
	t.Cleanup(srv.Close)
	a := New()
	a.providers = []provider.Config{{
		ID: "test", Preset: provider.Custom, Name: "Test",
		BaseURL: srv.URL, Models: []provider.Model{{ID: "test", Name: "Test", Tools: true}},
	}}
	return a
}
