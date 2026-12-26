package ports

import (
	"context"

	claimdomain "github.com/ambi/idmagic/backend/claimmapping/domain"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"

	"github.com/ambi/idmagic/backend/shared/spec"
)

type AccessTokenInput struct {
	Client *oauthdomain.OAuth2Client
	Sub    string
	// ExternalWorkload は WAG の外部主体に対する発行を表す。
	ExternalWorkload bool
	// WAG は外部ワークロードのトークンの発行の根拠で、ExternalWorkload のときに必須である。
	WAG              *oauthdomain.WAGIssuance
	Scopes           []string
	SenderConstraint *oauthdomain.SenderConstraint
	AuthTime         int64
	AMR              []string
	ACR              string
	// AgentID は client_credentials で発行したトークンに束縛された Agent の id。
	// 非空のとき agent_id / principal_type=agent claim を付与する。
	AgentID string
	// AgentChain は発行時に権限を支えた Agent の集合 (REQ-OAUTH2-012)。要求したクライアントに
	// 束縛された Agent と、トークン交換の入力が持っていた Agent である。非空のとき
	// agent_chain claim を付与する。principal_type は変えない。
	AgentChain []string
	// ApprovalRequestID は CIBA の承認から発行するときの承認リクエスト。交換の派生へ継承しない
	// (REQ-OAUTH2-065)。
	ApprovalRequestID string
	// Audiences は発行トークンの aud を明示指定する (RFC 8707 / RFC 8693)。
	// 空のときは Scopes からデフォルトの資源を推定し (RFC 9068 §3)、account スコープを含めば
	// レルムの発行者識別子 (レルムの IdMagic API) を、含まなければ Client.ClientID を
	// aud に用いる。len==1 なら単一文字列、
	// len>1 なら配列として書き込む。AllAccessTokensCarryAudience 不変条件のため
	// 結果の aud は常に 1 個以上になる。
	Audiences []string
	// Act は RFC 8693 §4.1 の actor claim。非 nil のとき act claim を付与する
	// (トークン交換の委任トークン用)。
	Act map[string]any
	// AuthorizationDetails は RFC 9396 の構造化詳細。非空のとき
	// authorization_details claim を付与する。RS の検証点となる。
	AuthorizationDetails []spec.AuthorizationDetail
	// ExpiresAt は管理発行 token など、通常の短期 TTL と異なる絶対期限を指定する。
	// 0 の場合は AccessTokenTTLSeconds を使う。
	ExpiresAt int64
	// MaxLifetimeSeconds は接続先が指定する、iat からの有効期間の上限である。0 は指定なし。
	MaxLifetimeSeconds int32
	// Managed は Authorization Server が lifecycle record を持つ管理発行 token を表す。
	Managed bool
	// ToolDiscovery は公開された MCP サーバーの一覧取得だけに使うトークンを表す (REQ-OAUTH2-096)。
	// IdMagic の検証はこの印を持つトークンを無効として扱う。
	ToolDiscovery bool
	// ScopesNarrowed は、接続先を指す Audiences について Scopes を主体の現在の割当に絞ったことを表す
	// (REQ-OAUTH2-124)。Audiences を持つのにこの印がなければ、署名器は発行を拒む。絞り忘れたグラントが割当を
	// 超えるスコープを発行しないための安全網で、接続先宛てでない Managed と ToolDiscovery には求めない。
	ScopesNarrowed bool
}

func (in AccessTokenInput) LifetimeSeconds(defaultSeconds int) int {
	if in.MaxLifetimeSeconds > 0 {
		return min(defaultSeconds, int(in.MaxLifetimeSeconds))
	}
	return defaultSeconds
}

type IDTokenInput struct {
	McpEntitlements []string
	Client          *oauthdomain.OAuth2Client
	User            *userdomain.User
	Scopes          []string
	Nonce           *string
	AuthTime        int64
	AMR             []string
	ACR             string
	// Sid は OIDC session id。空文字列は browser session を持たない発行を表す。
	Sid       string
	AtHashFor string // access token whose hash goes into at_hash
	// ResolveAttributeDefs はユーザのテナントに有効な属性定義 (builtin + custom) を
	// 返す。nil の場合は属性ベースの claim 生成をスキップする。
	ResolveAttributeDefs func(ctx context.Context, tenantID string) ([]userdomain.UserAttributeDef, error)
	// ClaimPolicy is Client's per-application claim release override.
	// nil means no override.
	ClaimPolicy *claimdomain.ClaimMappingPolicy
}

type TokenIssuer interface {
	SignAccessToken(ctx context.Context, in AccessTokenInput) (token, jti string, err error)
	SignIDToken(ctx context.Context, in IDTokenInput) (string, error)
	AccessTokenTTLSeconds() int
	IDTokenTTLSeconds() int
}
