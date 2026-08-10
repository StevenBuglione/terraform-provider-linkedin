package client

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestMCPClientInitializesAndCallsTool(t *testing.T) {
	var requests atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var message map[string]any
		if err := json.NewDecoder(r.Body).Decode(&message); err != nil {
			t.Fatal(err)
		}
		sequence := requests.Add(1)
		method, _ := message["method"].(string)
		switch sequence {
		case 1:
			if method != "initialize" {
				t.Fatalf("first method = %q", method)
			}
			w.Header().Set("Mcp-Session-Id", "session-1")
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-03-26","capabilities":{},"serverInfo":{"name":"test","version":"1"}}}`)
		case 2:
			if method != "notifications/initialized" || r.Header.Get("Mcp-Session-Id") != "session-1" {
				t.Fatalf("notification method/session = %q/%q", method, r.Header.Get("Mcp-Session-Id"))
			}
			w.WriteHeader(http.StatusAccepted)
		case 3:
			if method != "tools/call" || r.Header.Get("Mcp-Session-Id") != "session-1" {
				t.Fatalf("tool method/session = %q/%q", method, r.Header.Get("Mcp-Session-Id"))
			}
			params := message["params"].(map[string]any)
			if params["name"] != "get_my_profile" {
				t.Fatalf("params = %#v", params)
			}
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = fmt.Fprint(w, "event: message\ndata: {\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{\"content\":[{\"type\":\"text\",\"text\":\"{\\\"url\\\":\\\"https://www.linkedin.com/in/test/\\\"}\"}],\"isError\":false}}\n\n")
		default:
			t.Fatalf("unexpected request %d", sequence)
		}
	}))
	defer server.Close()

	mcp, err := NewMCPClient(server.URL, "", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	result, err := mcp.CallTool(context.Background(), "get_my_profile", map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if string(result) != `{"url":"https://www.linkedin.com/in/test/"}` {
		t.Fatalf("result = %s", result)
	}
}

func TestReadOnlyToolAllowlistRejectsWrites(t *testing.T) {
	configured := &Client{}
	_, err := configured.CallReadOnlyTool(context.Background(), "send_message", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "read-only allowlist") {
		t.Fatalf("error = %v", err)
	}
}

func TestMCPToolErrorIsActionable(t *testing.T) {
	var sequence atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request map[string]any
		_ = json.NewDecoder(r.Body).Decode(&request)
		switch sequence.Add(1) {
		case 1:
			w.Header().Set("Mcp-Session-Id", "s")
			_, _ = fmt.Fprint(w, `{"jsonrpc":"2.0","id":1,"result":{}}`)
		case 2:
			w.WriteHeader(http.StatusAccepted)
		case 3:
			_, _ = fmt.Fprint(w, `{"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"login required"}],"isError":true}}`)
		}
	}))
	defer server.Close()
	mcp, err := NewMCPClient(server.URL, "", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	_, err = mcp.CallTool(context.Background(), "get_my_profile", map[string]any{})
	if err == nil || !strings.Contains(err.Error(), "login required") {
		t.Fatalf("error = %v", err)
	}
}
