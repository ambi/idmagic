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
	ScopeHints            map[string]*PermissionImpact `json:"scope_hints,omitempty"`
	TenantID              string                       `json:"tenant_id"`
	ID                    string                       `json:"id"`
	Resource              string                       `json:"resource"`
	Name                  string                       `json:"name"`
	Scopes                []string                     `json:"scopes"`
	AccessTokenTTLSeconds int32                        `json:"access_token_ttl_seconds"`
	DPoPRequired          *bool                        `json:"dpop_bound_access_tokens_required,omitempty"`
	// AccessRules は評価できる操作。ここにない操作は不許可になる。
	AccessRules []ResourceAccessRule `json:"access_rules"`
	// AIApplicationIDs は、この接続先が AI アプリとして許可した OIDC のアプリケーションの ID である
	// (REQ-OAUTH2-121)。そのクライアントは割り当ての代わりに接続先の割当でトークンを得る (REQ-OAUTH2-122)。
	AIApplicationIDs []string               `json:"ai_application_ids,omitempty"`
	State            McpResourceServerState `json:"state"`
	CreatedAt        time.Time              `json:"created_at"`
	UpdatedAt        time.Time              `json:"updated_at"`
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

// AllowsAIApplication は、この接続先がアプリケーションを AI アプリとして許可したかを返す。
func (m McpResourceServer) AllowsAIApplication(applicationID string) bool {
	return applicationID != "" && slices.Contains(m.AIApplicationIDs, applicationID)
}

// MaxAIApplications は一つの接続先が許可できる AI アプリの数の上限である。
const MaxAIApplications = 50

// OfflineAccessScope はリフレッシュトークンの発行を求めるスコープである。リソースへの権限ではないので、
// リソースサーバーのスコープとの照合から除く (REQ-OAUTH2-054)。
const OfflineAccessScope = "offline_access"

// SupportedScopes は保護リソースのメタデータの scopes_supported に載せるスコープで、すべての接続先が持つ段階の
// スコープを登録のスコープの前に並べる (REQ-OAUTH2-126)。登録は段階のスコープの名前を持てないので重複しない。
func (m McpResourceServer) SupportedScopes() []string {
	return append(slices.Clone(spec.McpTierScopes), m.Scopes...)
}

// AllowsScope は、このリソースを指す要求が scope を求めてよいかを返す (REQ-OAUTH2-054)。段階のスコープは
// すべての接続先が持ち (REQ-OAUTH2-124)、offline_access はリソースへの権限ではないので比べない。
func (m McpResourceServer) AllowsScope(scope string) bool {
	return scope == OfflineAccessScope || spec.IsMcpTierScope(scope) || slices.Contains(m.Scopes, scope)
}

// DefaultScopesFor は、scope を省いてこのリソースを指した認可要求で、client が要求したものとして扱う
// スコープを返す (REQ-OAUTH2-054、REQ-OAUTH2-124)。三つの段階のスコープと、リソースのスコープのうち client が
// 登録したものに、client が offline_access を登録しリフレッシュを許されていれば offline_access を加える。
// 段階のスコープはクライアントの登録によらず含め、発行で割当に絞る。
func (m McpResourceServer) DefaultScopesFor(client OAuth2Client) []string {
	registered := strings.Fields(client.Scope)
	scopes := slices.Clone(spec.McpTierScopes)
	for _, scope := range m.Scopes {
		if scope != OfflineAccessScope && slices.Contains(registered, scope) && !slices.Contains(scopes, scope) {
			scopes = append(scopes, scope)
		}
	}
	if slices.Contains(registered, OfflineAccessScope) && slices.Contains(client.GrantTypes, spec.GrantRefreshToken) {
		scopes = append(scopes, OfflineAccessScope)
	}
	return scopes
}

func isAbsoluteURIWithoutFragment(value string) bool {
	parsed, err := url.Parse(value)
	if err != nil {
		return false
	}
	return parsed.IsAbs() && parsed.Fragment == ""
}

func (m McpResourceServer) Validate() error {
	if !ValidMcpAccessTokenTTLSeconds(m.TokenLifetimeSeconds()) {
		return errors.New("access_token_ttl_seconds must be between 60 and 600")
	}
	if err := m.validateScopeHints(); err != nil {
		return err
	}
	if slices.ContainsFunc(m.Scopes, spec.IsMcpTierScope) {
		return errors.New("scopes must not include the tier scopes")
	}
	if len(m.AIApplicationIDs) > MaxAIApplications {
		return errors.New("too many ai applications")
	}
	for i, id := range m.AIApplicationIDs {
		if id == "" || slices.Contains(m.AIApplicationIDs[:i], id) {
			return errors.New("ai application ids must be distinct and non-empty")
		}
	}
	if err := spec.All(
		spec.Required("ID", m.ID),
		spec.Required("Resource", m.Resource, spec.URL(), spec.Must(isAbsoluteURIWithoutFragment,
			"resource must be an absolute URI without a fragment (RFC 8707 §2)")),
		spec.Required("Name", m.Name, spec.Chars(1, spec.LengthDisplayName)),
		spec.Required("State", m.State, spec.Must(McpResourceServerState.Valid, "mcp resource server state is not in enum")),
		spec.Required("CreatedAt", m.CreatedAt),
		spec.Required("UpdatedAt", m.UpdatedAt),
	); err != nil {
		return err
	}
	return m.validateAccessRules()
}
