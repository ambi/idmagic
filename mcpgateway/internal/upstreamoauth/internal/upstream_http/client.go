// Package upstream_http は UpstreamOAuth の外向き HTTP を実装する。接続先の検査は
// shared/security/safehttp に委ね、本文の上限、リダイレクトの拒否、OAuth の応答の解釈を担う。
package upstream_http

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

	"github.com/ambi/idmagic/idmagic/shared/security/safehttp"
	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
	upstreamoauthports "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/ports"
)

const (
	requestTimeout       = 30 * time.Second
	maxTokenResponseSize = 1 << 16
)

// Client は ports.UpstreamClient の実装である。
type Client struct {
	HTTP *http.Client
}

// New は公開アドレスだけへ接続し、リダイレクトを追わないクライアントを返す。
func New() *Client {
	httpClient := safehttp.NewClient(safehttp.Config{
		DialTimeout: 5 * time.Second, TLSTimeout: 5 * time.Second, RequestTimeout: requestTimeout,
		ValidateURL: func(string) error { return nil },
	})
	return &Client{HTTP: withoutRedirects(httpClient)}
}

// NewWithHTTPClient は与えられた通信でクライアントを作る。リダイレクトは同じく追わない。
func NewWithHTTPClient(httpClient *http.Client) *Client {
	return &Client{HTTP: withoutRedirects(httpClient)}
}

// withoutRedirects はリダイレクトを結果として返す。追うと規則を通らない宛先へトークンが届く。
func withoutRedirects(client *http.Client) *http.Client {
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return client
}

// OpenMCP は同じ安全な transport を使って応答を開く。要求を再作成するための
// GetBody を持たせず、Transport にも POST の再送を許さない。
func (c *Client) OpenMCP(ctx context.Context, request upstreamoauthports.OutboundRequest) (*http.Response, error) {
	outbound, err := http.NewRequestWithContext(ctx, request.Method, request.URL, bytes.NewReader(request.Body))
	if err != nil {
		return nil, upstreamoauthports.ErrUpstreamUnreachable
	}
	for _, name := range []string{"Accept", "Content-Type", "Mcp-Protocol-Version", "Mcp-Method", "Mcp-Name", "Mcp-Session-Id"} {
		if value := request.Headers[http.CanonicalHeaderKey(name)]; value != "" {
			outbound.Header.Set(name, value)
		}
	}
	outbound.GetBody = nil
	outbound.Header.Set("Authorization", "Bearer "+request.AccessToken)
	client := *c.HTTP
	client.Timeout = 120 * time.Second
	response, err := client.Do(outbound)
	if err != nil {
		return nil, upstreamoauthports.ErrUpstreamUnreachable
	}
	return response, nil
}

// ExchangeCode は認可コードをトークンへ交換する。
func (c *Client) ExchangeCode(ctx context.Context, client upstreamoauthports.OAuthClient, code, verifier, redirectURI string) (upstreamoauthports.TokenResponse, error) {
	return c.token(ctx, client, url.Values{
		"grant_type": {"authorization_code"}, "code": {code}, "code_verifier": {verifier}, "redirect_uri": {redirectURI},
	})
}

// Refresh は更新トークンでトークンを更新する。
func (c *Client) Refresh(ctx context.Context, client upstreamoauthports.OAuthClient, refreshToken string) (upstreamoauthports.TokenResponse, error) {
	return c.token(ctx, client, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
}

// Revoke は RFC 7009 の失効を試す。
func (c *Client) Revoke(ctx context.Context, client upstreamoauthports.OAuthClient, token, tokenTypeHint string) error {
	response, err := c.postForm(ctx, client, client.RevocationEndpoint, url.Values{"token": {token}, "token_type_hint": {tokenTypeHint}})
	if err != nil {
		return err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("revocation returned status %d", response.StatusCode)
	}
	return nil
}

func (c *Client) postForm(ctx context.Context, client upstreamoauthports.OAuthClient, endpoint string, form url.Values) (*http.Response, error) {
	basic := true
	switch client.AuthMethod {
	case upstreamoauthdomain.AuthMethodClientSecretPost:
		basic = false
		form.Set("client_id", client.ClientID)
		form.Set("client_secret", client.ClientSecret)
	case upstreamoauthdomain.AuthMethodNone:
		basic = false
		form.Set("client_id", client.ClientID)
	case upstreamoauthdomain.AuthMethodClientSecretBasic:
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, upstreamoauthports.ErrUpstreamUnreachable
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	// JSON を既定にしない上流があるので明示する。
	request.Header.Set("Accept", "application/json")
	if basic {
		// RFC 6749 §2.3.1: 資格情報は form-urlencoded してから Basic にする。
		request.SetBasicAuth(url.QueryEscape(client.ClientID), url.QueryEscape(client.ClientSecret))
	}
	response, err := c.HTTP.Do(request)
	if err != nil {
		return nil, upstreamoauthports.ErrUpstreamUnreachable
	}
	return response, nil
}

func (c *Client) token(ctx context.Context, client upstreamoauthports.OAuthClient, form url.Values) (upstreamoauthports.TokenResponse, error) {
	if client.Resource != "" {
		form.Set("resource", client.Resource)
	}
	response, err := c.postForm(ctx, client, client.TokenEndpoint, form)
	if err != nil {
		return upstreamoauthports.TokenResponse{}, err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maxTokenResponseSize+1))
	if err != nil || len(body) > maxTokenResponseSize {
		return upstreamoauthports.TokenResponse{}, &upstreamoauthports.TokenEndpointError{Status: response.StatusCode}
	}
	return parseTokenResponse(response, body)
}

func parseTokenResponse(response *http.Response, body []byte) (upstreamoauthports.TokenResponse, error) {
	var parsed struct {
		AccessToken  string `json:"access_token"`
		TokenType    string `json:"token_type"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    *int64 `json:"expires_in"`
		Scope        string `json:"scope"`
		Error        string `json:"error"`
	}
	mediaType, _, _ := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if mediaType != "application/json" || json.Unmarshal(body, &parsed) != nil {
		return upstreamoauthports.TokenResponse{}, &upstreamoauthports.TokenEndpointError{Status: response.StatusCode}
	}
	if response.StatusCode != http.StatusOK || parsed.Error != "" {
		return upstreamoauthports.TokenResponse{}, &upstreamoauthports.TokenEndpointError{Status: response.StatusCode, OAuthError: parsed.Error}
	}
	if parsed.AccessToken == "" || !strings.EqualFold(parsed.TokenType, "bearer") {
		return upstreamoauthports.TokenResponse{}, &upstreamoauthports.TokenEndpointError{Status: response.StatusCode}
	}
	result := upstreamoauthports.TokenResponse{AccessToken: parsed.AccessToken, RefreshToken: parsed.RefreshToken}
	if parsed.Scope != "" {
		// RFC 6749 §3.3 の区切りは空白だが、GitHub はカンマで返す。
		result.Scopes = strings.FieldsFunc(parsed.Scope, func(r rune) bool { return r == ' ' || r == ',' })
	}
	if parsed.ExpiresIn != nil {
		result.ExpiresIn = upstreamoauthdomain.TokenLifetime(*parsed.ExpiresIn)
	}
	return result, nil
}

var _ upstreamoauthports.UpstreamClient = (*Client)(nil)
