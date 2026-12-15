package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const mcpProtocolVersion = "2024-11-05"

// validateHTTPURL checks that a remote MCP endpoint uses http or https with a host.
func validateHTTPURL(value string) error {
	parsed, err := url.Parse(strings.TrimSpace(value))
	if err != nil || parsed.Scheme != "http" && parsed.Scheme != "https" || parsed.Host == "" {
		return fmt.Errorf("mcp server URL must be a complete http or https address")
	}
	return nil
}

// doHTTP sends one JSON-RPC payload to the HTTP MCP endpoint with session and configured headers.
func (c *Client) doHTTP(ctx context.Context, payload []byte) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.cfg.URL, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", mcpProtocolVersion)
	for name, value := range c.cfg.Headers {
		if strings.TrimSpace(name) != "" {
			req.Header.Set(name, value)
		}
	}
	c.mu.Lock()
	if c.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", c.sessionID)
	}
	client := c.httpClient
	if client == nil {
		client = http.DefaultClient
	}
	c.mu.Unlock()
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		c.fail(err.Error())
		return nil, err
	}
	if sid := resp.Header.Get("Mcp-Session-Id"); sid != "" {
		c.mu.Lock()
		c.sessionID = sid
		c.mu.Unlock()
	}
	return resp, nil
}

// callHTTP sends one JSON-RPC request and returns the matching result from a JSON or SSE reply.
func (c *Client) callHTTP(ctx context.Context, method string, params any, timeout time.Duration) (json.RawMessage, error) {
	if err := validateHTTPURL(c.cfg.URL); err != nil {
		return nil, err
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	c.mu.Lock()
	if c.failed != "" {
		failed := c.failed
		c.mu.Unlock()
		return nil, errors.New(failed)
	}
	c.nextID++
	id := c.nextID
	c.mu.Unlock()
	payload, err := json.Marshal(rpcRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params})
	if err != nil {
		return nil, err
	}
	resp, err := c.doHTTP(callCtx, payload)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("mcp server returned %s: %s", resp.Status, strings.TrimSpace(string(msg)))
	}
	if strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		return readHTTPStream(resp.Body, id, c)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("mcp server returned an empty reply")
	}
	var msg struct {
		Result json.RawMessage `json:"result"`
		Error  *struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(data, &msg); err != nil {
		return nil, fmt.Errorf("mcp server reply: %w", err)
	}
	if msg.Error != nil {
		return nil, fmt.Errorf("mcp error %d: %s", msg.Error.Code, msg.Error.Message)
	}
	return msg.Result, nil
}

// notifyHTTP sends one JSON-RPC notification without waiting for a result.
func (c *Client) notifyHTTP(ctx context.Context, method string) error {
	if err := validateHTTPURL(c.cfg.URL); err != nil {
		return err
	}
	payload, err := json.Marshal(rpcRequest{JSONRPC: "2.0", Method: method})
	if err != nil {
		return err
	}
	resp, err := c.doHTTP(ctx, payload)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("mcp server returned %s", resp.Status)
	}
	return nil
}

// readHTTPStream reads SSE messages until the matching JSON-RPC response arrives.
func readHTTPStream(reader io.Reader, id int64, c *Client) (json.RawMessage, error) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var dataLines []string
	handle := func() (json.RawMessage, bool, error) {
		if len(dataLines) == 0 {
			return nil, false, nil
		}
		payload := strings.Join(dataLines, "\n")
		dataLines = nil
		var msg struct {
			ID     int64           `json:"id"`
			Result json.RawMessage `json:"result"`
			Method string          `json:"method"`
			Params json.RawMessage `json:"params"`
			Error  *struct {
				Code    int    `json:"code"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if err := json.Unmarshal([]byte(payload), &msg); err != nil {
			return nil, false, fmt.Errorf("mcp server event: %w", err)
		}
		if msg.Method != "" && msg.ID == 0 {
			c.note(rpcResponse{Method: msg.Method, Params: msg.Params})
			return nil, false, nil
		}
		if msg.ID != id {
			return nil, false, nil
		}
		if msg.Error != nil {
			return nil, true, fmt.Errorf("mcp error %d: %s", msg.Error.Code, msg.Error.Message)
		}
		return msg.Result, true, nil
	}
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" {
			result, done, err := handle()
			if err != nil {
				return nil, err
			}
			if done {
				return result, nil
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if payload, ok := strings.CutPrefix(line, "data:"); ok {
			dataLines = append(dataLines, strings.TrimSpace(payload))
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if result, done, err := handle(); err != nil {
		return nil, err
	} else if done {
		return result, nil
	}
	return nil, fmt.Errorf("mcp server stream ended without a reply")
}
