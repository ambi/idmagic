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
	// AuthMethodNone は PKCE だけを使う公開クライアントである。自動で登録したコネクタだけが持つ。
	AuthMethodNone TokenEndpointAuthMethod = "none"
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
	RegistrationMethod      RegistrationMethod
	// Issuer と Resource は検出で登録したコネクタだけが持つ。資格情報はこの発行者に、トークンはこの
	// 保護リソースに束縛する (REQ-UPSTREAMOAUTH-021)。
	Issuer   string
	Resource string
	// ResponseIssRequired は、iss のない認可応答を拒むことを表す (REQ-UPSTREAMOAUTH-004)。
	ResponseIssRequired bool
	Version             int64
	CreatedAt           time.Time
	UpdatedAt           time.Time
}

// Validate は REQ-UPSTREAMOAUTH-001 の定義の検証を行う。
func (c Connector) Validate() error {
	if strings.TrimSpace(c.Name) == "" || c.ClientID == "" {
		return fmt.Errorf("%w: name and client_id are required", ErrInvalidConnector)
	}
	if err := c.validateRegistration(); err != nil {
		return err
	}
	if c.Status != ConnectorActive && c.Status != ConnectorDisabled {
		return fmt.Errorf("%w: unknown status", ErrInvalidConnector)
	}
	endpoints := []string{c.AuthorizationEndpoint, c.TokenEndpoint}
	if c.RevocationEndpoint != "" {
		endpoints = append(endpoints, c.RevocationEndpoint)
	}
	for _, endpoint := range endpoints {
		if _, err := ParseOutboundURL(endpoint); err != nil {
			return fmt.Errorf("%w: endpoint: %w", ErrInvalidConnector, err)
		}
	}
	return nil
}

func (c Connector) validateRegistration() error {
	switch c.RegistrationMethod {
	case RegistrationManual, RegistrationMetadataDocument, RegistrationDynamic:
	default:
		return fmt.Errorf("%w: unknown registration_method", ErrInvalidConnector)
	}
	switch c.TokenEndpointAuthMethod {
	case AuthMethodClientSecretBasic, AuthMethodClientSecretPost:
		if c.ClientSecret == "" {
			return fmt.Errorf("%w: client_secret is required", ErrInvalidConnector)
		}
	case AuthMethodNone:
		if c.RegistrationMethod == RegistrationManual || c.ClientSecret != "" {
			return fmt.Errorf("%w: only a registered public client can omit authentication", ErrInvalidConnector)
		}
	default:
		return fmt.Errorf("%w: unknown token_endpoint_auth_method", ErrInvalidConnector)
	}
	return nil
}

// AcceptsUpdate は、検出で登録したコネクタの束縛を保つ更新かを返す (REQ-UPSTREAMOAUTH-021)。
func (c Connector) AcceptsUpdate(updated Connector) bool {
	if c.Issuer == "" {
		return true
	}
	if c.AuthorizationEndpoint != updated.AuthorizationEndpoint || c.TokenEndpoint != updated.TokenEndpoint || c.RevocationEndpoint != updated.RevocationEndpoint {
		return false
	}
	return c.RegistrationMethod == RegistrationManual ||
		c.ClientID == updated.ClientID && c.ClientSecret == updated.ClientSecret && c.TokenEndpointAuthMethod == updated.TokenEndpointAuthMethod
}

// AcceptsResponseIssuer は認可応答の iss を RFC 9207 §2.4 に従って照合する。発行者を知らないコネクタは
// 照合する値を持たないので受け入れる。
func (c Connector) AcceptsResponseIssuer(iss string) bool {
	if c.Issuer == "" {
		return true
	}
	if iss == "" {
		return !c.ResponseIssRequired
	}
	return iss == c.Issuer
}

// Covers は、保管したトークンを target へ送ってよいかを返す。保護リソースと同じオリジンの、同じパスか
// 下のパスだけを許す (REQ-UPSTREAMOAUTH-016)。
func (c Connector) Covers(target *url.URL) bool {
	if c.Resource == "" {
		return true
	}
	resource, err := url.Parse(c.Resource)
	if err != nil || Origin(resource) != Origin(target) {
		return false
	}
	base := strings.TrimSuffix(resource.EscapedPath(), "/")
	return target.EscapedPath() == base || strings.HasPrefix(target.EscapedPath(), base+"/")
}

// ParseOutboundURL は外向きの URL の静的な条件を確かめる。実際の接続先の検査は外向きの
// クライアントが接続の時点で行う (REQ-UPSTREAMOAUTH-010)。
func ParseOutboundURL(raw string) (*url.URL, error) {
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
