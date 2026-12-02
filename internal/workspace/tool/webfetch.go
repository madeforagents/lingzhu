package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strings"
	"time"

	"lingzhu/internal/assistant/agent"
	"lingzhu/internal/assistant/permission"
)

const (
	webFetchDefaultTimeout = 30 * time.Second
	webFetchMaxTimeout     = 120 * time.Second
	webFetchMaxBytes       = 2 * 1024 * 1024
	webFetchMaxRedirects   = 5
	webFetchUserAgent      = "Lingzhu-Agent/1.0 (+https://github.com/egoist/mygo)"
)

// WebFetch reads an HTTP or HTTPS page as text, Markdown or HTML.
type WebFetch struct{}

type webFetchInput struct {
	URL     string `json:"url"`
	Format  string `json:"format"`
	Timeout int    `json:"timeout"`
}

func (WebFetch) Name() string { return "webfetch" }

func (WebFetch) Definition() agent.ToolDef {
	return definition("webfetch",
		"Fetch content from an HTTP or HTTPS URL and return it as text, markdown, or HTML. Markdown is the default. Use this for documentation or pages the workspace does not hold; prefer read, grep and glob for local files. This tool is read-only.",
		`{"type":"object","properties":{"url":{"type":"string","description":"The HTTP or HTTPS URL to fetch"},"format":{"type":"string","enum":["text","markdown","html"],"description":"The format to return the content in. Defaults to markdown."},"timeout":{"type":"integer","description":"Optional timeout in seconds (maximum: 120)"}},"required":["url"]}`)
}

func (WebFetch) Requests(input json.RawMessage, _ Env) ([]permission.Request, error) {
	var in webFetchInput
	if err := decode(input, &in); err != nil {
		return nil, err
	}
	target, err := parseWebURL(in.URL)
	if err != nil {
		return nil, err
	}
	resource := target.String()
	return []permission.Request{{
		Action:    "webfetch",
		Resources: []string{resource},
		Save:      []string{resource},
	}}, nil
}

func (WebFetch) Run(ctx context.Context, input json.RawMessage, _ Env) (agent.ToolResult, error) {
	var in webFetchInput
	if err := decode(input, &in); err != nil {
		return agent.ToolResult{}, err
	}
	target, err := parseWebURL(in.URL)
	if err != nil {
		return agent.ToolResult{}, err
	}
	format, err := webFetchFormat(in.Format)
	if err != nil {
		return agent.ToolResult{}, err
	}
	timeout, err := webFetchTimeout(in.Timeout)
	if err != nil {
		return agent.ToolResult{}, err
	}
	client := &http.Client{
		Timeout: timeout,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= webFetchMaxRedirects {
				return fmt.Errorf("too many redirects (more than %d)", webFetchMaxRedirects)
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("redirected to %s; only http and https are allowed", req.URL.Scheme)
			}
			return nil
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return agent.ToolResult{}, err
	}
	req.Header.Set("User-Agent", webFetchUserAgent)
	req.Header.Set("Accept", webFetchAccept(format))
	progress := newProgressThrottle(ctx)
	progress.report(func() string { return "connecting to " + target.Host })
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return agent.ToolResult{}, ctx.Err()
		}
		return agent.ToolResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return agent.ToolResult{}, fmt.Errorf("the page returned %s", resp.Status)
	}
	var body bytes.Buffer
	reader := io.LimitReader(resp.Body, webFetchMaxBytes+1)
	buf := make([]byte, 32*1024)
	for {
		n, readErr := reader.Read(buf)
		if n > 0 {
			body.Write(buf[:n])
			received := body.Len()
			progress.report(func() string { return "received " + byteSize(received) })
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			if ctx.Err() != nil {
				return agent.ToolResult{}, ctx.Err()
			}
			return agent.ToolResult{}, readErr
		}
	}
	if body.Len() > webFetchMaxBytes {
		return agent.ToolResult{}, fmt.Errorf("the response is larger than %d bytes", webFetchMaxBytes)
	}
	content := body.String()
	contentType := resp.Header.Get("Content-Type")
	mediaType, _, _ := mime.ParseMediaType(contentType)
	if mediaType == "" {
		mediaType = strings.ToLower(strings.TrimSpace(strings.Split(contentType, ";")[0]))
	}
	if !webFetchReadable(mediaType) {
		return agent.ToolResult{}, fmt.Errorf("unsupported content type %q", contentType)
	}
	switch {
	case strings.Contains(mediaType, "html"):
		switch format {
		case "markdown":
			progress.report(func() string { return "converting page to markdown" })
			content = htmlToMarkdown(content)
		case "text":
			progress.report(func() string { return "converting page to text" })
			content = htmlToText(content)
		}
	case format == "markdown" && strings.Contains(mediaType, "json"):
		content = "```json\n" + strings.TrimSpace(content) + "\n```"
	}
	if strings.TrimSpace(content) == "" {
		return agent.ToolResult{}, fmt.Errorf("the page returned no readable content")
	}
	return agent.ToolResult{Output: content}, nil
}

// parseWebURL checks a fetch target and drops its fragment, which never reaches the server.
func parseWebURL(value string) (*url.URL, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, fmt.Errorf("a URL is required")
	}
	target, err := url.Parse(value)
	if err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}
	if target.Scheme != "http" && target.Scheme != "https" {
		return nil, fmt.Errorf("the URL must use http:// or https://")
	}
	if target.Host == "" {
		return nil, fmt.Errorf("the URL has no host")
	}
	if target.User != nil {
		return nil, fmt.Errorf("the URL must not include credentials")
	}
	target.Fragment = ""
	return target, nil
}

func webFetchFormat(value string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "markdown":
		return "markdown", nil
	case "text":
		return "text", nil
	case "html":
		return "html", nil
	default:
		return "", fmt.Errorf("unknown format %q; use text, markdown or html", value)
	}
}

func webFetchTimeout(seconds int) (time.Duration, error) {
	if seconds == 0 {
		return webFetchDefaultTimeout, nil
	}
	if seconds < 0 || time.Duration(seconds)*time.Second > webFetchMaxTimeout {
		return 0, fmt.Errorf("the timeout must be between 1 and %d seconds", int(webFetchMaxTimeout/time.Second))
	}
	return time.Duration(seconds) * time.Second, nil
}

func webFetchAccept(format string) string {
	switch format {
	case "text":
		return "text/plain;q=1.0, text/markdown;q=0.9, text/html;q=0.8, */*;q=0.1"
	case "html":
		return "text/html;q=1.0, application/xhtml+xml;q=0.9, text/plain;q=0.8, */*;q=0.1"
	default:
		return "text/markdown;q=1.0, text/plain;q=0.9, text/html;q=0.8, */*;q=0.1"
	}
}

// webFetchReadable reports whether a response body is text the model can use. An empty type is read as text rather than refused.
func webFetchReadable(mediaType string) bool {
	if mediaType == "" || strings.HasPrefix(mediaType, "text/") {
		return true
	}
	switch mediaType {
	case "application/json", "application/xml", "application/xhtml+xml",
		"application/javascript", "application/x-yaml", "application/yaml":
		return true
	}
	return false
}
