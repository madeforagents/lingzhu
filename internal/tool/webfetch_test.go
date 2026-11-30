package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func fetchServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/json":
			w.Header().Set("Content-Type", "application/json")
			fmt.Fprint(w, `{"ok":true}`)
		case "/missing":
			http.NotFound(w, r)
		default:
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			fmt.Fprint(w, `<html><head><title>Hidden title</title><style>.x{}</style></head><body>
				<h1>Docs</h1>
				<p>Hello <strong>world</strong> and <a href="/guide">guide</a>.</p>
				<script>bad()</script>
				<ul><li>One</li><li>Two</li></ul>
				<pre><code>a := 1
b := 2</code></pre>
			</body></html>`)
		}
	}))
}

func TestWebFetchReadsHTML(t *testing.T) {
	server := fetchServer(t)
	defer server.Close()
	env := testEnv(t)
	result := runTool(t, WebFetch{}, env, webFetchInput{URL: server.URL + "/docs"})
	out := result.Output
	for _, want := range []string{"# Docs", "Hello **world**", "[guide](/guide)", "- One", "a := 1"} {
		if !strings.Contains(out, want) {
			t.Errorf("markdown %q lacks %q", out, want)
		}
	}
	for _, unwanted := range []string{"Hidden title", "bad()", ".x{}"} {
		if strings.Contains(out, unwanted) {
			t.Errorf("markdown keeps %q: %q", unwanted, out)
		}
	}
	text := runTool(t, WebFetch{}, env, webFetchInput{URL: server.URL, Format: "text"}).Output
	if strings.Contains(text, "# Docs") || strings.Contains(text, "**world**") {
		t.Errorf("text has markup: %q", text)
	}
	if !strings.Contains(text, "Docs") || !strings.Contains(text, "One") {
		t.Errorf("text misses content: %q", text)
	}
	html := runTool(t, WebFetch{}, env, webFetchInput{URL: server.URL, Format: "html"}).Output
	if !strings.Contains(html, "<h1>Docs</h1>") {
		t.Errorf("html %q", html)
	}
}

func TestWebFetchJSONAndErrors(t *testing.T) {
	server := fetchServer(t)
	defer server.Close()
	env := testEnv(t)
	jsonOut := runTool(t, WebFetch{}, env, webFetchInput{URL: server.URL + "/json"}).Output
	if !strings.Contains(jsonOut, "```json") || !strings.Contains(jsonOut, `"ok":true`) {
		t.Errorf("json %q", jsonOut)
	}
	for _, input := range []webFetchInput{
		{URL: server.URL + "/missing"},
		{URL: "ftp://example.com/file"},
		{URL: "https://user:pass@example.com/"},
		{URL: server.URL, Format: "pdf"},
	} {
		if _, err := (WebFetch{}).Run(context.Background(), mustJSON(t, input), env); err == nil {
			t.Errorf("accepted %+v", input)
		}
	}
}

func TestWebFetchRequests(t *testing.T) {
	requests, err := WebFetch{}.Requests(json.RawMessage(`{"url":"https://example.com/a#part"}`), Env{})
	if err != nil {
		t.Fatal(err)
	}
	if len(requests) != 1 || requests[0].Action != "webfetch" || requests[0].Resources[0] != "https://example.com/a" {
		t.Errorf("requests %+v", requests)
	}
}

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
