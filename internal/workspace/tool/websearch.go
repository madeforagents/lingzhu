package tool

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"

	xhtml "golang.org/x/net/html"
)

// SearchResult is one hit from a web search provider.
type SearchResult struct {
	Title   string
	URL     string
	Snippet string
}

// SearchProvider finds web pages for a query.
type SearchProvider interface {
	Search(ctx context.Context, query string, count int) ([]SearchResult, error)
}

// searchUserAgent is how the keyless provider presents itself; search pages expect a browser.
const searchUserAgent = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/124.0 Safari/537.36"

// WebSearch finds current information on the web through the configured provider.
type WebSearch struct{}

type webSearchInput struct {
	Query string `json:"query"`
	Count int    `json:"count"`
}

func (WebSearch) Name() string { return "websearch" }

func (WebSearch) Definition() agent.ToolDef {
	return definition("websearch",
		"Search the web for current information or pages whose URL is unknown. Returns titles, URLs and snippets; use webfetch on the most relevant URL for details.",
		`{"type":"object","properties":{"query":{"type":"string","description":"What to search for"},"count":{"type":"integer","description":"How many results, defaults to 5, capped at 10"}},"required":["query"]}`)
}

func (t WebSearch) Requests(input json.RawMessage, env Env) ([]permission.Request, error) {
	var in webSearchInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	if strings.TrimSpace(in.Query) == "" {
		return nil, fmt.Errorf("query must not be empty")
	}
	return []permission.Request{{
		Action:    "websearch",
		Resources: []string{in.Query},
		Save:      []string{in.Query},
	}}, nil
}

func (t WebSearch) Run(ctx context.Context, input json.RawMessage, env Env) (agent.ToolResult, error) {
	var in webSearchInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	query := strings.TrimSpace(in.Query)
	if query == "" {
		return agent.ToolResult{}, fmt.Errorf("query must not be empty")
	}
	if env.Search == nil {
		return agent.ToolResult{}, fmt.Errorf("web search is not configured")
	}
	count := in.Count
	if count <= 0 {
		count = 5
	}
	if count > 10 {
		count = 10
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	results, err := env.Search.Search(ctx, query, count)
	if err != nil {
		return agent.ToolResult{}, err
	}
	if len(results) == 0 {
		return agent.ToolResult{Output: "No results for " + query}, nil
	}
	var b strings.Builder
	for i, r := range results {
		fmt.Fprintf(&b, "%d. [%s](%s)\n", i+1, r.Title, r.URL)
		if snippet := strings.Join(strings.Fields(r.Snippet), " "); snippet != "" {
			fmt.Fprintf(&b, "   %s\n", clipRunes(snippet, 300))
		}
	}
	output := strings.TrimSpace(b.String())
	agent.ReportToolProgress(ctx, agent.ToolProgress{Output: output})
	return agent.ToolResult{Output: output}, nil
}

// clipRunes clips text to at most n runes.
func clipRunes(text string, n int) string {
	runes := []rune(text)
	if len(runes) > n {
		return string(runes[:n]) + "…"
	}
	return text
}

// BingSearch is the keyless provider: it reads Bing's result page. It can break when the page changes or the service refuses automated readers.
type BingSearch struct {
	HTTP *http.Client
	URL  string
}

func (p BingSearch) Search(ctx context.Context, query string, count int) ([]SearchResult, error) {
	endpoint := p.URL
	if endpoint == "" {
		endpoint = "https://www.bing.com/search"
	}
	u, err := url.Parse(endpoint)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("q", query)
	u.RawQuery = q.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", searchUserAgent)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9")
	resp, err := searchHTTP(p.HTTP).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("bing search returned %s", resp.Status)
	}
	results := parseBingResults(string(body), count)
	if len(results) == 0 {
		return nil, fmt.Errorf("bing search returned no results (it may be refusing automated requests); add an Exa or Tavily API key in Preferences")
	}
	return results, nil
}

// TavilySearch is the Tavily API provider.
type TavilySearch struct {
	APIKey string
	HTTP   *http.Client
	URL    string
}

func (p TavilySearch) Search(ctx context.Context, query string, count int) ([]SearchResult, error) {
	endpoint := p.URL
	if endpoint == "" {
		endpoint = "https://api.tavily.com/search"
	}
	body, err := json.Marshal(map[string]any{
		"query":          query,
		"max_results":    count,
		"include_answer": false,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+p.APIKey)
	}
	resp, err := searchHTTP(p.HTTP).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("tavily search returned %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	var decoded struct {
		Results []struct {
			Title   string `json:"title"`
			URL     string `json:"url"`
			Content string `json:"content"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, err
	}
	out := make([]SearchResult, 0, min(count, len(decoded.Results)))
	for _, r := range decoded.Results {
		out = append(out, SearchResult{Title: r.Title, URL: r.URL, Snippet: r.Content})
		if len(out) >= count {
			break
		}
	}
	return out, nil
}

// ExaSearch is the Exa API provider.
type ExaSearch struct {
	APIKey string
	HTTP   *http.Client
	URL    string
}

func (p ExaSearch) Search(ctx context.Context, query string, count int) ([]SearchResult, error) {
	endpoint := p.URL
	if endpoint == "" {
		endpoint = "https://api.exa.ai/search"
	}
	body, err := json.Marshal(map[string]any{
		"query":      query,
		"numResults": count,
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if p.APIKey != "" {
		req.Header.Set("x-api-key", p.APIKey)
	}
	resp, err := searchHTTP(p.HTTP).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("exa search returned %s: %s", resp.Status, strings.TrimSpace(string(data)))
	}
	var decoded struct {
		Results []struct {
			Title      string   `json:"title"`
			URL        string   `json:"url"`
			Highlights []string `json:"highlights"`
			Text       string   `json:"text"`
		} `json:"results"`
	}
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, err
	}
	out := make([]SearchResult, 0, min(count, len(decoded.Results)))
	for _, r := range decoded.Results {
		snippet := strings.Join(r.Highlights, " ")
		if snippet == "" {
			snippet = r.Text
		}
		out = append(out, SearchResult{Title: r.Title, URL: r.URL, Snippet: snippet})
		if len(out) >= count {
			break
		}
	}
	return out, nil
}

// searchHTTP returns the provider's client or the default.
func searchHTTP(client *http.Client) *http.Client {
	if client != nil {
		return client
	}
	return http.DefaultClient
}

// parseBingResults reads result blocks out of a Bing results page.
func parseBingResults(source string, count int) []SearchResult {
	doc, err := xhtml.Parse(strings.NewReader(source))
	if err != nil {
		return nil
	}
	var out []SearchResult
	var walk func(*xhtml.Node)
	walk = func(n *xhtml.Node) {
		if len(out) >= count {
			return
		}
		if n.Type == xhtml.ElementNode && hasClass(n, "b_algo") {
			if result, ok := bingResult(n); ok {
				out = append(out, result)
			}
			return
		}
		for c := n.FirstChild; c != nil && len(out) < count; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	return out
}

// bingResult reads one result block's link and snippet.
func bingResult(block *xhtml.Node) (SearchResult, bool) {
	var result SearchResult
	var find func(*xhtml.Node)
	find = func(n *xhtml.Node) {
		if n.Type == xhtml.ElementNode {
			if n.Data == "a" && result.Title == "" {
				if href := attr(n, "href"); href != "" {
					result.Title = strings.TrimSpace(nodeText(n))
					result.URL = bingURL(href)
				}
			}
			if hasClass(n, "b_caption") && result.Snippet == "" {
				result.Snippet = strings.TrimSpace(nodeText(n))
			}
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			find(c)
		}
	}
	find(block)
	return result, result.Title != "" && result.URL != ""
}

// bingURL resolves Bing's redirect links to the result's own address when needed.
func bingURL(href string) string {
	u, err := url.Parse(href)
	if err != nil {
		return href
	}
	if u.Host != "" && !strings.HasSuffix(u.Host, "bing.com") {
		return href
	}
	encoded := u.Query().Get("u")
	encoded = strings.TrimPrefix(encoded, "a1")
	if encoded == "" {
		return href
	}
	decoded, err := base64.RawURLEncoding.DecodeString(encoded)
	if err != nil {
		return href
	}
	return string(decoded)
}

// hasClass reports whether a node carries a class.
func hasClass(n *xhtml.Node, class string) bool {
	return slices.Contains(strings.Fields(attr(n, "class")), class)
}

// nodeText reads a node's text with single spaces.
func nodeText(n *xhtml.Node) string {
	var b strings.Builder
	var walk func(*xhtml.Node)
	walk = func(c *xhtml.Node) {
		if c.Type == xhtml.TextNode {
			b.WriteString(c.Data)
			b.WriteString(" ")
		}
		for child := c.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(n)
	return strings.Join(strings.Fields(b.String()), " ")
}
