package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAPIClientLifecycle(t *testing.T) {
	t.Helper()
	var createdPayload map[string]any
	var calls []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		if strings.HasPrefix(r.URL.Path, "/rest/posts/") && !strings.Contains(r.URL.EscapedPath(), "urn%3Ali%3Ashare%3A42") {
			t.Fatalf("post URN was not encoded in path: %q", r.URL.EscapedPath())
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Fatalf("Authorization = %q", got)
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v2/userinfo":
			_ = json.NewEncoder(w).Encode(map[string]any{"sub": "abc123", "name": "Test Person"})
		case r.Method == http.MethodPost && r.URL.Path == "/rest/posts":
			if got := r.Header.Get("Linkedin-Version"); got != "202607" {
				t.Fatalf("Linkedin-Version = %q", got)
			}
			if got := r.Header.Get("X-Restli-Protocol-Version"); got != "2.0.0" {
				t.Fatalf("X-Restli-Protocol-Version = %q", got)
			}
			if err := json.NewDecoder(r.Body).Decode(&createdPayload); err != nil {
				t.Fatal(err)
			}
			w.Header().Set("x-restli-id", "urn:li:share:42")
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/rest/posts/"):
			_ = json.NewEncoder(w).Encode(map[string]any{
				"id":             "urn:li:share:42",
				"author":         "urn:li:person:abc123",
				"commentary":     "hello",
				"visibility":     "PUBLIC",
				"lifecycleState": "PUBLISHED",
				"distribution":   map[string]any{"feedDistribution": "MAIN_FEED"},
			})
		case r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/rest/posts/"):
			if got := r.Header.Get("X-RestLi-Method"); got != "PARTIAL_UPDATE" {
				t.Fatalf("update X-RestLi-Method = %q", got)
			}
			w.WriteHeader(http.StatusNoContent)
		case r.Method == http.MethodDelete && strings.HasPrefix(r.URL.Path, "/rest/posts/"):
			if got := r.Header.Get("X-RestLi-Method"); got != "DELETE" {
				t.Fatalf("delete X-RestLi-Method = %q", got)
			}
			w.WriteHeader(http.StatusNoContent)
		default:
			http.Error(w, "unexpected request", http.StatusNotFound)
		}
	}))
	defer server.Close()

	api, err := NewAPIClient(server.URL, "test-token", "202607", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	info, err := api.UserInfo(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if info.Sub != "abc123" {
		t.Fatalf("sub = %q", info.Sub)
	}
	id, err := api.CreatePost(context.Background(), CreatePostRequest{
		Author:           "urn:li:person:abc123",
		Commentary:       "hello",
		Visibility:       "PUBLIC",
		FeedDistribution: "MAIN_FEED",
	})
	if err != nil {
		t.Fatal(err)
	}
	if id != "urn:li:share:42" {
		t.Fatalf("id = %q", id)
	}
	if createdPayload["commentary"] != "hello" {
		t.Fatalf("create payload = %#v", createdPayload)
	}
	post, err := api.GetPost(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	if post.Commentary != "hello" || post.Distribution.FeedDistribution != "MAIN_FEED" {
		t.Fatalf("post = %#v", post)
	}
	if err := api.UpdatePost(context.Background(), id, "updated"); err != nil {
		t.Fatal(err)
	}
	if err := api.DeletePost(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 5 {
		t.Fatalf("calls = %#v", calls)
	}
}

func TestAPIClientRequiresToken(t *testing.T) {
	api, err := NewAPIClient("https://api.linkedin.example", "", "202607", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = api.UserInfo(context.Background())
	if err == nil || !strings.Contains(err.Error(), "LINKEDIN_ACCESS_TOKEN") {
		t.Fatalf("error = %v", err)
	}
}

func TestAPIClientReturnsHTTPError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `{"message":"missing scope"}`)
	}))
	defer server.Close()
	api, err := NewAPIClient(server.URL, "token", "202607", server.Client())
	if err != nil {
		t.Fatal(err)
	}
	_, err = api.UserInfo(context.Background())
	if !IsStatus(err, http.StatusForbidden) || !strings.Contains(err.Error(), "missing scope") {
		t.Fatalf("error = %v", err)
	}
}
