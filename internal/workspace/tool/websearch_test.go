package tool

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The keyless provider reads Bing result blocks, resolving redirect links.
func TestBingSearchParsesResults(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("q") != "go release" {
			t.Errorf("query %q", r.URL.Query().Get("q"))
		}
		io.WriteString(w, `<html><body>
		<li class="b_algo"><h2><a href="https://go.dev/doc/devel/release">Go Releases</a></h2><div class="b_caption"><p>Release notes for every version.</p></div></li>
		<li class="b_algo"><h2><a href="https://www.bing.com/ck/a?u=a1aHR0cHM6Ly9leGFtcGxlLmNvbS9kb2Nz">Docs</a></h2><p>Second snippet</p></li>
		</body></html>`)
	}))
	defer srv.Close()
	provider := BingSearch{URL: srv.URL}
	results, err := provider.Search(context.Background(), "go release", 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 2 {
		t.Fatalf("results %+v", results)
	}
	if results[0].Title != "Go Releases" || results[0].URL != "https://go.dev/doc/devel/release" || !strings.Contains(results[0].Snippet, "Release notes") {
		t.Errorf("first %+v", results[0])
	}
	if results[1].URL != "https://example.com/docs" {
		t.Errorf("redirect not resolved %+v", results[1])
	}
}

// The API providers map their JSON shapes onto results.
func TestAPISearchProviders(t *testing.T) {
	tavily := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tvly-test" {
			t.Errorf("tavily auth %q", r.Header.Get("Authorization"))
		}
		io.WriteString(w, `{"results":[{"title":"T","url":"https://t.example","content":"snippet"}]}`)
	}))
	defer tavily.Close()
	got, err := (TavilySearch{APIKey: "tvly-test", URL: tavily.URL}).Search(context.Background(), "q", 5)
	if err != nil || len(got) != 1 || got[0].Snippet != "snippet" {
		t.Fatalf("tavily %+v err %v", got, err)
	}

	exa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-api-key") != "exa-test" {
			t.Errorf("exa auth %q", r.Header.Get("x-api-key"))
		}
		io.WriteString(w, `{"results":[{"title":"E","url":"https://e.example","highlights":["one","two"]}]}`)
	}))
	defer exa.Close()
	got, err = (ExaSearch{APIKey: "exa-test", URL: exa.URL}).Search(context.Background(), "q", 5)
	if err != nil || len(got) != 1 || got[0].Snippet != "one two" {
		t.Fatalf("exa %+v err %v", got, err)
	}
}

// The tool formats results and refuses to run unconfigured.
func TestWebSearchTool(t *testing.T) {
	env := testEnv(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"results":[{"title":"T","url":"https://t.example","content":"body"}]}`)
	}))
	defer srv.Close()
	env.Search = TavilySearch{URL: srv.URL}
	out := runTool(t, WebSearch{}, env, webSearchInput{Query: "anything", Count: 3}).Output
	if !strings.Contains(out, "[T](https://t.example)") || !strings.Contains(out, "body") {
		t.Errorf("output %q", out)
	}
	env.Search = nil
	data := []byte(`{"query":"anything"}`)
	if _, err := (WebSearch{}).Run(context.Background(), data, env); err == nil {
		t.Error("unconfigured websearch ran")
	}
	requests, err := (WebSearch{}).Requests(data, env)
	if err != nil || len(requests) != 1 || requests[0].Action != "websearch" {
		t.Errorf("requests %+v err %v", requests, err)
	}
}
