package client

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
	"sync"
)

const mcpProtocolVersion = "2025-03-26"

var ReadOnlyMCPTools = map[string]struct{}{
	"get_person_profile":    {},
	"get_my_profile":        {},
	"get_sidebar_profiles":  {},
	"get_inbox":             {},
	"get_conversation":      {},
	"search_conversations":  {},
	"get_company_profile":   {},
	"get_company_posts":     {},
	"search_companies":      {},
	"get_company_employees": {},
	"search_jobs":           {},
	"get_saved_jobs":        {},
	"search_people":         {},
	"get_job_details":       {},
	"get_feed":              {},
	"search_posts":          {},
}

type Client struct {
	API *APIClient
	MCP *MCPClient
}

type MCPClient struct {
	endpoint    string
	bearerToken string
	httpClient  *http.Client

	mu          sync.Mutex
	sessionID   string
	initialized bool
	nextID      int64
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
}

type rpcError struct {
	Code    int             `json:"code"`
	Message string          `json:"message"`
	Data    json.RawMessage `json:"data,omitempty"`
}

type toolCallResult struct {
	Content []struct {
		Type string `json:"type"`
		Text string `json:"text,omitempty"`
	} `json:"content"`
	StructuredContent json.RawMessage `json:"structuredContent"`
	IsError           bool            `json:"isError"`
}

type mcpHTTPError struct {
	StatusCode int
	Body       string
}

func (e *mcpHTTPError) Error() string {
	if e.Body == "" {
		return fmt.Sprintf("LinkedIn MCP endpoint returned HTTP %d", e.StatusCode)
	}
	return fmt.Sprintf("LinkedIn MCP endpoint returned HTTP %d: %s", e.StatusCode, e.Body)
}

func NewMCPClient(endpoint, bearerToken string, httpClient *http.Client) (*MCPClient, error) {
	endpoint = strings.TrimSpace(endpoint)
	parsed, err := url.Parse(endpoint)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("invalid LinkedIn MCP endpoint %q", endpoint)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("LinkedIn MCP endpoint must not contain credentials")
	}
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &MCPClient{
		endpoint:    endpoint,
		bearerToken: strings.TrimSpace(bearerToken),
		httpClient:  httpClient,
		nextID:      1,
	}, nil
}

func (c *Client) CallReadOnlyTool(ctx context.Context, name string, arguments map[string]any) (json.RawMessage, error) {
	if _, allowed := ReadOnlyMCPTools[name]; !allowed {
		return nil, fmt.Errorf("MCP tool %q is not in the provider's read-only allowlist", name)
	}
	return c.CallMCPTool(ctx, name, arguments)
}

func (c *Client) CallMCPTool(ctx context.Context, name string, arguments map[string]any) (json.RawMessage, error) {
	if c == nil || c.MCP == nil {
		return nil, fmt.Errorf("LinkedIn MCP endpoint is not configured; set mcp_endpoint or LINKEDIN_MCP_ENDPOINT")
	}
	return c.MCP.CallTool(ctx, name, arguments)
}

func (c *MCPClient) CallTool(ctx context.Context, name string, arguments map[string]any) (json.RawMessage, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if err := c.initializeLocked(ctx); err != nil {
		return nil, err
	}
	result, err := c.callToolLocked(ctx, name, arguments)
	var httpErr *mcpHTTPError
	if errors.As(err, &httpErr) && httpErr.StatusCode == http.StatusNotFound {
		c.initialized = false
		c.sessionID = ""
		if initErr := c.initializeLocked(ctx); initErr != nil {
			return nil, initErr
		}
		return c.callToolLocked(ctx, name, arguments)
	}
	return result, err
}

func (c *MCPClient) initializeLocked(ctx context.Context) error {
	if c.initialized {
		return nil
	}

	response, err := c.requestLocked(ctx, "initialize", map[string]any{
		"protocolVersion": mcpProtocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    "terraform-provider-linkedin",
			"version": "dev",
		},
	})
	if err != nil {
		return fmt.Errorf("initialize LinkedIn MCP session: %w", err)
	}
	if response.Error != nil {
		return formatRPCError("initialize", response.Error)
	}

	if err := c.notifyLocked(ctx, "notifications/initialized", map[string]any{}); err != nil {
		return fmt.Errorf("complete LinkedIn MCP initialization: %w", err)
	}
	c.initialized = true
	return nil
}

func (c *MCPClient) callToolLocked(ctx context.Context, name string, arguments map[string]any) (json.RawMessage, error) {
	response, err := c.requestLocked(ctx, "tools/call", map[string]any{
		"name":      name,
		"arguments": arguments,
	})
	if err != nil {
		return nil, err
	}
	if response.Error != nil {
		return nil, formatRPCError("call tool "+name, response.Error)
	}

	var result toolCallResult
	if err := json.Unmarshal(response.Result, &result); err != nil {
		return nil, fmt.Errorf("decode MCP tool %q result: %w", name, err)
	}
	if result.IsError {
		messages := make([]string, 0, len(result.Content))
		for _, item := range result.Content {
			if item.Text != "" {
				messages = append(messages, item.Text)
			}
		}
		return nil, fmt.Errorf("LinkedIn MCP tool %q failed: %s", name, strings.Join(messages, "\n"))
	}

	if len(result.StructuredContent) > 0 && string(result.StructuredContent) != "null" {
		return compactJSON(result.StructuredContent)
	}
	if len(result.Content) == 1 && result.Content[0].Text != "" {
		text := []byte(result.Content[0].Text)
		if json.Valid(text) {
			return compactJSON(text)
		}
		return json.Marshal(map[string]string{"text": result.Content[0].Text})
	}
	return json.Marshal(map[string]any{"content": result.Content})
}

func compactJSON(input []byte) (json.RawMessage, error) {
	var output bytes.Buffer
	if err := json.Compact(&output, input); err != nil {
		return nil, fmt.Errorf("compact JSON: %w", err)
	}
	return output.Bytes(), nil
}

func (c *MCPClient) requestLocked(ctx context.Context, method string, params any) (*rpcResponse, error) {
	id := c.nextID
	c.nextID++
	payload := map[string]any{
		"jsonrpc": "2.0",
		"id":      id,
		"method":  method,
		"params":  params,
	}
	body, contentType, err := c.postLocked(ctx, payload)
	if err != nil {
		return nil, err
	}
	return decodeRPCResponse(body, contentType)
}

func (c *MCPClient) notifyLocked(ctx context.Context, method string, params any) error {
	payload := map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	}
	_, _, err := c.postLocked(ctx, payload)
	return err
}

func (c *MCPClient) postLocked(ctx context.Context, payload any) ([]byte, string, error) {
	encoded, err := json.Marshal(payload)
	if err != nil {
		return nil, "", fmt.Errorf("encode MCP request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, bytes.NewReader(encoded))
	if err != nil {
		return nil, "", fmt.Errorf("build MCP request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", mcpProtocolVersion)
	if c.sessionID != "" {
		req.Header.Set("Mcp-Session-Id", c.sessionID)
	}
	if c.bearerToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.bearerToken)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("call LinkedIn MCP endpoint: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if sessionID := strings.TrimSpace(resp.Header.Get("Mcp-Session-Id")); sessionID != "" {
		c.sessionID = sessionID
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	if err != nil {
		return nil, "", fmt.Errorf("read LinkedIn MCP response: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, "", &mcpHTTPError{StatusCode: resp.StatusCode, Body: strings.TrimSpace(string(body))}
	}
	return body, resp.Header.Get("Content-Type"), nil
}

func decodeRPCResponse(body []byte, contentType string) (*rpcResponse, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return &rpcResponse{}, nil
	}
	if strings.Contains(strings.ToLower(contentType), "text/event-stream") {
		scanner := bufio.NewScanner(bytes.NewReader(body))
		scanner.Buffer(make([]byte, 64*1024), maxResponseBody)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if !strings.HasPrefix(line, "data:") {
				continue
			}
			data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
			var response rpcResponse
			if err := json.Unmarshal([]byte(data), &response); err != nil {
				continue
			}
			if len(response.ID) > 0 || response.Error != nil {
				return &response, nil
			}
		}
		if err := scanner.Err(); err != nil {
			return nil, fmt.Errorf("scan MCP event stream: %w", err)
		}
		return nil, fmt.Errorf("MCP event stream did not contain a JSON-RPC response")
	}

	var response rpcResponse
	if err := json.Unmarshal(body, &response); err != nil {
		return nil, fmt.Errorf("decode MCP JSON-RPC response: %w", err)
	}
	return &response, nil
}

func formatRPCError(operation string, rpcErr *rpcError) error {
	if len(rpcErr.Data) > 0 {
		return fmt.Errorf("MCP %s failed (%d): %s (%s)", operation, rpcErr.Code, rpcErr.Message, strings.TrimSpace(string(rpcErr.Data)))
	}
	return fmt.Errorf("MCP %s failed (%d): %s", operation, rpcErr.Code, rpcErr.Message)
}
