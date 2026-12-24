// Package domain は UpstreamOAuth のコネクタ、接続、代理実行の判定を持つ。
package domain

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

// ConnectorStatus はコネクタの状態である。
type ConnectorStatus string

const (
	ConnectorActive   ConnectorStatus = "active"
	ConnectorDisabled ConnectorStatus = "disabled"
)

// TokenEndpointAuthMethod は上流のトークンエンドポイントでのクライアント認証である。
type TokenEndpointAuthMethod string

const (
	AuthMethodClientSecretBasic TokenEndpointAuthMethod = "client_secret_basic"
	AuthMethodClientSecretPost  TokenEndpointAuthMethod = "client_secret_post"
)

// ErrInvalidConnector はコネクタの定義が REQ-UPSTREAMOAUTH-001 の検証を通らないことを表す。
var ErrInvalidConnector = errors.New("invalid connector")

// Connector は管理者が定義する外部サービスの設定である。
type Connector struct {
	ID                      string
	TenantID                string
	Name                    string
	Status                  ConnectorStatus
	AuthorizationEndpoint   string
	TokenEndpoint           string
	RevocationEndpoint      string
	ClientID                string
	TokenEndpointAuthMethod TokenEndpointAuthMethod
	ClientSecret            string
	AllowedScopes           []string
	Version                 int64
	CreatedAt               time.Time
	UpdatedAt               time.Time
}

// Validate は REQ-UPSTREAMOAUTH-001 の定義の検証を行う。
func (c Connector) Validate() error {
	if strings.TrimSpace(c.Name) == "" || c.ClientID == "" || c.ClientSecret == "" {
		return fmt.Errorf("%w: name, client_id and client_secret are required", ErrInvalidConnector)
	}
	if c.Status != ConnectorActive && c.Status != ConnectorDisabled {
		return fmt.Errorf("%w: unknown status", ErrInvalidConnector)
	}
	if c.TokenEndpointAuthMethod != AuthMethodClientSecretBasic && c.TokenEndpointAuthMethod != AuthMethodClientSecretPost {
		return fmt.Errorf("%w: unknown token_endpoint_auth_method", ErrInvalidConnector)
	}
	endpoints := []string{c.AuthorizationEndpoint, c.TokenEndpoint}
	if c.RevocationEndpoint != "" {
		endpoints = append(endpoints, c.RevocationEndpoint)
	}
	for _, endpoint := range endpoints {
		if _, err := parseOutboundURL(endpoint); err != nil {
			return fmt.Errorf("%w: endpoint: %w", ErrInvalidConnector, err)
		}
	}
	return nil
}

// parseOutboundURL は外向きの URL の静的な条件を確かめる。実際の接続先の検査は外向きの
// クライアントが接続の時点で行う (REQ-UPSTREAMOAUTH-010)。
func parseOutboundURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, errors.New("not a URL")
	}
	if parsed.Scheme != "https" || parsed.Hostname() == "" {
		return nil, errors.New("must be an absolute https URL")
	}
	if parsed.User != nil || parsed.Fragment != "" || strings.HasSuffix(raw, "#") {
		return nil, errors.New("must not contain user information or a fragment")
	}
	if addr, err := netip.ParseAddr(parsed.Hostname()); err == nil && !isPublicLiteral(addr.Unmap()) {
		return nil, errors.New("must not name an internal address")
	}
	if host := strings.ToLower(parsed.Hostname()); host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return nil, errors.New("must not name an internal address")
	}
	return parsed, nil
}

func isPublicLiteral(addr netip.Addr) bool {
	return !addr.IsPrivate() && !addr.IsLoopback() && !addr.IsLinkLocalUnicast() && !addr.IsLinkLocalMulticast() &&
		!addr.IsUnspecified() && !addr.IsMulticast()
}

// Origin は URL の正規化したオリジンを返す。https の既定のポートは省く。
func Origin(u *url.URL) string {
	host := strings.ToLower(u.Hostname())
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port := u.Port(); port != "" && port != "443" {
		return "https://" + host + ":" + port
	}
	return "https://" + host
}
