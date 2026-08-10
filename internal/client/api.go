package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
)

const maxResponseBody = 16 << 20

type APIClient struct {
	baseURL     string
	accessToken string
	apiVersion  string
	httpClient  *http.Client
}

type UserInfo struct {
	Sub           string `json:"sub"`
	Name          string `json:"name"`
	GivenName     string `json:"given_name"`
	FamilyName    string `json:"family_name"`
	Picture       string `json:"picture"`
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	Locale        string `json:"locale"`
}

type CreatePostRequest struct {
	Author                    string
	Commentary                string
	Visibility                string
	FeedDistribution          string
	IsReshareDisabledByAuthor bool
}

type Post struct {
	ID                        string `json:"id"`
	Author                    string `json:"author"`
	Commentary                string `json:"commentary"`
	Visibility                string `json:"visibility"`
	LifecycleState            string `json:"lifecycleState"`
	IsReshareDisabledByAuthor bool   `json:"isReshareDisabledByAuthor"`
	CreatedAt                 int64  `json:"createdAt"`
	LastModifiedAt            int64  `json:"lastModifiedAt"`
	Distribution              struct {
		FeedDistribution string `json:"feedDistribution"`
	} `json:"distribution"`
}

func NewAPIClient(baseURL, accessToken, apiVersion string, httpClient *http.Client) (*APIClient, error) {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	parsed, err := url.Parse(baseURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		return nil, fmt.Errorf("invalid LinkedIn API base URL %q", baseURL)
	}
	if parsed.User != nil {
		return nil, fmt.Errorf("LinkedIn API base URL must not contain credentials")
	}
	if httpClient == nil {
		httpClient = http.DefaultClient
	}
	return &APIClient{
		baseURL:     baseURL,
		accessToken: strings.TrimSpace(accessToken),
		apiVersion:  strings.TrimSpace(apiVersion),
		httpClient:  httpClient,
	}, nil
}

func (c *APIClient) UserInfo(ctx context.Context) (*UserInfo, error) {
	var info UserInfo
	if err := c.doJSON(ctx, http.MethodGet, "/v2/userinfo", nil, "", &info); err != nil {
		return nil, err
	}
	if info.Sub == "" {
		return nil, fmt.Errorf("LinkedIn userinfo response did not contain a sub identifier")
	}
	return &info, nil
}

func (c *APIClient) CreatePost(ctx context.Context, input CreatePostRequest) (string, error) {
	payload := map[string]any{
		"author":     input.Author,
		"commentary": input.Commentary,
		"visibility": input.Visibility,
		"distribution": map[string]any{
			"feedDistribution":               input.FeedDistribution,
			"targetEntities":                 []any{},
			"thirdPartyDistributionChannels": []any{},
		},
		"lifecycleState":            "PUBLISHED",
		"isReshareDisabledByAuthor": input.IsReshareDisabledByAuthor,
	}
	resp, err := c.do(ctx, http.MethodPost, "/rest/posts", payload, "")
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	id := strings.TrimSpace(resp.Header.Get("x-restli-id"))
	if id == "" {
		return "", fmt.Errorf("LinkedIn create-post response did not include the x-restli-id header")
	}
	return id, nil
}

func (c *APIClient) GetPost(ctx context.Context, id string) (*Post, error) {
	var post Post
	path := "/rest/posts/" + escapePostID(id)
	if err := c.doJSON(ctx, http.MethodGet, path, nil, "", &post); err != nil {
		return nil, err
	}
	if post.ID == "" {
		post.ID = id
	}
	return &post, nil
}

func (c *APIClient) UpdatePost(ctx context.Context, id, commentary string) error {
	payload := map[string]any{
		"patch": map[string]any{
			"$set": map[string]any{"commentary": commentary},
		},
	}
	resp, err := c.do(ctx, http.MethodPost, "/rest/posts/"+escapePostID(id), payload, "PARTIAL_UPDATE")
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func (c *APIClient) DeletePost(ctx context.Context, id string) error {
	resp, err := c.do(ctx, http.MethodDelete, "/rest/posts/"+escapePostID(id), nil, "DELETE")
	if err != nil {
		return err
	}
	return resp.Body.Close()
}

func escapePostID(id string) string {
	// url.PathEscape intentionally leaves RFC 3986 pchar delimiters such as
	// colons unescaped. LinkedIn's Posts API examples require an encoded URN.
	return strings.ReplaceAll(url.PathEscape(id), ":", "%3A")
}

func (c *APIClient) doJSON(ctx context.Context, method, path string, payload any, restliMethod string, output any) error {
	resp, err := c.do(ctx, method, path, payload, restliMethod)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBody)).Decode(output); err != nil {
		return fmt.Errorf("decode LinkedIn API response: %w", err)
	}
	return nil
}

func (c *APIClient) do(ctx context.Context, method, path string, payload any, restliMethod string) (*http.Response, error) {
	if c.accessToken == "" {
		return nil, fmt.Errorf("LinkedIn access token is not configured; set access_token or LINKEDIN_ACCESS_TOKEN")
	}

	var body io.Reader
	if payload != nil {
		encoded, err := json.Marshal(payload)
		if err != nil {
			return nil, fmt.Errorf("encode LinkedIn API request: %w", err)
		}
		body = bytes.NewReader(encoded)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, body)
	if err != nil {
		return nil, fmt.Errorf("build LinkedIn API request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.accessToken)
	req.Header.Set("Accept", "application/json")
	if payload != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if strings.HasPrefix(path, "/rest/") {
		req.Header.Set("Linkedin-Version", c.apiVersion)
		req.Header.Set("X-Restli-Protocol-Version", "2.0.0")
	}
	if restliMethod != "" {
		req.Header.Set("X-RestLi-Method", restliMethod)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("call LinkedIn API: %w", err)
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		return resp, nil
	}
	defer func() { _ = resp.Body.Close() }()
	errorBody, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseBody))
	return nil, &HTTPError{
		StatusCode: resp.StatusCode,
		Method:     method,
		URL:        c.baseURL + path,
		Body:       strings.TrimSpace(string(errorBody)),
	}
}
