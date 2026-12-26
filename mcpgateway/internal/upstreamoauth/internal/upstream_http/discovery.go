package upstream_http

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/ambi/idmagic/mcpgateway/internal/shared/mcp"
	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
	upstreamoauthports "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/ports"
)

// maxDocumentSize は検出で読む一つの本文の上限である (REQ-UPSTREAMOAUTH-020)。
const maxDocumentSize = 64 << 10

// Probe は資格情報のない tools/list を送る。認証が要る MCP サーバーは、メソッドを処理する前に 401 を返す。
func (c *Client) Probe(ctx context.Context, url string) (int, []string, error) {
	body, err := mcp.ToolsListRequest(nil)
	if err != nil {
		return 0, nil, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, nil, upstreamoauthports.ErrUpstreamUnreachable
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Mcp-Protocol-Version", mcp.ProtocolVersion)
	request.Header.Set("Mcp-Method", mcp.MethodToolsList)
	response, err := c.HTTP.Do(request)
	if err != nil {
		return 0, nil, upstreamoauthports.ErrUpstreamUnreachable
	}
	_ = response.Body.Close()
	return response.StatusCode, response.Header.Values("WWW-Authenticate"), nil
}

// GetDocument は JSON の文書を取得する。
func (c *Client) GetDocument(ctx context.Context, url string) (int, []byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return 0, nil, upstreamoauthports.ErrUpstreamUnreachable
	}
	request.Header.Set("Accept", "application/json")
	return c.document(request)
}

func (c *Client) document(request *http.Request) (int, []byte, error) {
	response, err := c.HTTP.Do(request)
	if err != nil {
		return 0, nil, upstreamoauthports.ErrUpstreamUnreachable
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxDocumentSize+1))
	if err != nil {
		return 0, nil, upstreamoauthports.ErrUpstreamUnreachable
	}
	if len(body) > maxDocumentSize {
		return response.StatusCode, nil, upstreamoauthports.ErrDocumentTooLarge
	}
	return response.StatusCode, body, nil
}

// RegisterClient は RFC 7591 の登録を要求する。
func (c *Client) RegisterClient(ctx context.Context, registration upstreamoauthports.ClientRegistration) (upstreamoauthports.RegisteredClient, error) {
	payload, err := json.Marshal(map[string]any{
		"client_name": registration.ClientName, "redirect_uris": []string{registration.RedirectURI}, "application_type": "web",
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"},
		"token_endpoint_auth_method": registration.AuthMethod,
	})
	if err != nil {
		return upstreamoauthports.RegisteredClient{}, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, registration.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return upstreamoauthports.RegisteredClient{}, upstreamoauthports.ErrClientRegistrationRefused
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
	status, body, err := c.document(request)
	if err != nil || status != http.StatusCreated && status != http.StatusOK {
		return upstreamoauthports.RegisteredClient{}, upstreamoauthports.ErrClientRegistrationRefused
	}
	return parseRegisteredClient(body, registration.AuthMethod)
}

// parseRegisteredClient は、要求した認証方式で期限なく使える資格情報だけを受け入れる (REQ-UPSTREAMOAUTH-021)。
func parseRegisteredClient(body []byte, requested upstreamoauthdomain.TokenEndpointAuthMethod) (upstreamoauthports.RegisteredClient, error) {
	var parsed struct {
		ClientID   string                                      `json:"client_id"`
		Secret     string                                      `json:"client_secret"`
		ExpiresAt  int64                                       `json:"client_secret_expires_at"`
		AuthMethod upstreamoauthdomain.TokenEndpointAuthMethod `json:"token_endpoint_auth_method"`
	}
	if json.Unmarshal(body, &parsed) != nil || parsed.ClientID == "" || parsed.AuthMethod != "" && parsed.AuthMethod != requested {
		return upstreamoauthports.RegisteredClient{}, upstreamoauthports.ErrClientRegistrationRefused
	}
	if requested == upstreamoauthdomain.AuthMethodNone {
		return upstreamoauthports.RegisteredClient{ClientID: parsed.ClientID}, nil
	}
	if parsed.Secret == "" || parsed.ExpiresAt != 0 {
		return upstreamoauthports.RegisteredClient{}, upstreamoauthports.ErrClientRegistrationRefused
	}
	return upstreamoauthports.RegisteredClient{ClientID: parsed.ClientID, ClientSecret: parsed.Secret}, nil
}

var _ upstreamoauthports.DiscoveryClient = (*Client)(nil)
