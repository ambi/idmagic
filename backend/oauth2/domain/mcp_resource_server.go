package domain

// McpResourceServer は MCP resource server (ツール/データソース) の tenant-scoped 登録。
// canonical resource URI と許可 scope を所有し、Protected Resource Metadata
// (RFC 9728) と resource indicator (RFC 8707) 検証の基準になる。

import (
	"errors"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/ambi/idmagic/backend/shared/spec"
)

type McpResourceServerState string

const (
	McpResourceServerActive   McpResourceServerState = "active"
	McpResourceServerDisabled McpResourceServerState = "disabled"
)

func (s McpResourceServerState) Valid() bool {
	switch s {
	case McpResourceServerActive, McpResourceServerDisabled:
		return true
	}
	return false
}

type McpResourceServer struct {
	ScopeDescriptions     map[string]ScopeDescription `json:"scope_descriptions,omitempty"`
	TenantID              string                      `json:"tenant_id"`
	ID                    string                      `json:"id"`
	Resource              string                      `json:"resource"`
	Name                  string                      `json:"name"`
	Scopes                []string                    `json:"scopes"`
	AccessTokenTTLSeconds int32                       `json:"access_token_ttl_seconds"`
	DPoPRequired          *bool                       `json:"dpop_bound_access_tokens_required,omitempty"`
	// ClientID は、この MCP サーバーの承認とトークン交換を要求するクライアントである (REQ-OAUTH2-143)。空なら両方を受けない。
	ClientID string `json:"client_id,omitempty"`
	// Downstream は、ClientID のクライアントが subject_token を交換できる宛先である。
	Downstream *McpDownstream         `json:"downstream,omitempty"`
	State      McpResourceServerState `json:"state"`
	CreatedAt  time.Time              `json:"created_at"`
	UpdatedAt  time.Time              `json:"updated_at"`
}

func (m McpResourceServer) IsActive() bool { return m.State == McpResourceServerActive }

func (m McpResourceServer) RequiresDPoP() bool {
	return m.DPoPRequired == nil || *m.DPoPRequired
}

const DefaultMcpAccessTokenTTLSeconds int32 = 600

func ValidMcpAccessTokenTTLSeconds(seconds int32) bool {
	return seconds >= 60 && seconds <= DefaultMcpAccessTokenTTLSeconds
}

// TokenLifetimeSeconds は、旧来の登録のゼロ値をデフォルトとして扱う。
// 接続先のない発行には上限を追加しない。
func (m *McpResourceServer) TokenLifetimeSeconds() int32 {
	if m == nil {
		return 0
	}
	if m.AccessTokenTTLSeconds == 0 {
		return DefaultMcpAccessTokenTTLSeconds
	}
	return m.AccessTokenTTLSeconds
}

// OfflineAccessScope はリフレッシュトークンの発行を求めるスコープである。リソースへの権限ではないので、
// リソースサーバーのスコープとの照合から除く (REQ-OAUTH2-054)。
const OfflineAccessScope = "offline_access"

// SupportedScopes は保護リソースのメタデータの scopes_supported に載せるスコープである (REQ-OAUTH2-126)。
func (m McpResourceServer) SupportedScopes() []string {
	return append([]string{}, m.Scopes...)
}

// AllowsScope は、このリソースを指す要求が scope を求めてよいかを返す (REQ-OAUTH2-054)。offline_access は
// リソースへの権限ではないので比べない。
func (m McpResourceServer) AllowsScope(scope string) bool {
	return scope == OfflineAccessScope || slices.Contains(m.Scopes, scope)
}

// DefaultScopesFor は、scope を省いてこのリソースを指した認可要求で、client が要求したものとして扱う
// スコープを返す (REQ-OAUTH2-054、REQ-OAUTH2-124)。リソースのすべてのスコープに、client が offline_access を
// 登録しリフレッシュを許されていれば offline_access を加える。リソースのスコープはクライアントの登録によらず
// 含め、発行で割当に絞る。
func (m McpResourceServer) DefaultScopesFor(client OAuth2Client) []string {
	registered := strings.Fields(client.Scope)
	scopes := []string{}
	for _, scope := range m.Scopes {
		if scope != OfflineAccessScope && !slices.Contains(scopes, scope) {
			scopes = append(scopes, scope)
		}
	}
	if slices.Contains(registered, OfflineAccessScope) && slices.Contains(client.GrantTypes, spec.GrantRefreshToken) {
		scopes = append(scopes, OfflineAccessScope)
	}
	return scopes
}

// HoldsAnyScope は、トークンのスコープがこの接続先のスコープを一つ以上持つかを返す。スコープを登録していない
// 接続先では、発行の時点で割当を確かめているので真を返す (REQ-OAUTH2-124)。
func (m McpResourceServer) HoldsAnyScope(granted []string) bool {
	return len(m.Scopes) == 0 || slices.ContainsFunc(m.Scopes, func(scope string) bool { return slices.Contains(granted, scope) })
}

func isAbsoluteURIWithoutFragment(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	return parsed.IsAbs() && parsed.Fragment == ""
}

// AcceptsClient は、clientID がこの MCP サーバーの承認とトークン交換を要求できるかを返す (REQ-OAUTH2-143)。
func (m McpResourceServer) AcceptsClient(clientID string) bool {
	return clientID != "" && m.IsActive() && m.ClientID == clientID
}

func (m McpResourceServer) validateDownstream() error {
	if m.Downstream == nil {
		return nil
	}
	if m.ClientID == "" {
		return errors.New("downstream requires client_id")
	}
	if m.Downstream.Resource == m.Resource {
		return errors.New("downstream resource must differ from resource")
	}
	return m.Downstream.validate()
}

func (m McpResourceServer) Validate() error {
	if !ValidMcpAccessTokenTTLSeconds(m.TokenLifetimeSeconds()) {
		return errors.New("access_token_ttl_seconds must be between 60 and 600")
	}
	if err := m.validateScopeDescriptions(); err != nil {
		return err
	}
	if err := m.validateDownstream(); err != nil {
		return err
	}
	return spec.All(
		spec.Required("ID", m.ID),
		spec.Required("Resource", m.Resource, spec.URL(), spec.Must(isAbsoluteURIWithoutFragment,
			"resource must be an absolute URI without a fragment (RFC 8707 §2)")),
		spec.Required("Name", m.Name, spec.Chars(1, spec.LengthDisplayName)),
		spec.Required("State", m.State, spec.Must(McpResourceServerState.Valid, "mcp resource server state is not in enum")),
		spec.Required("CreatedAt", m.CreatedAt),
		spec.Required("UpdatedAt", m.UpdatedAt),
	)
}
