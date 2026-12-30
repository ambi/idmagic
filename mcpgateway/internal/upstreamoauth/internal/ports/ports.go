// Package ports は UpstreamOAuth の作用の境界を定める。
package ports

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
)

var (
	ErrSubjectInactive = errors.New("connection owner is inactive")
	// ErrConnectorConflict は名前の重複か、読んだ後の変更を表す。
	ErrConnectorConflict = errors.New("connector conflict")
	// ErrUpstreamUnreachable は上流へ到達できないか、時間内に応答しないことを表す。
	ErrUpstreamUnreachable = errors.New("upstream unreachable")
	// ErrDocumentTooLarge はメタデータの本文が上限を超えることを表す。
	ErrDocumentTooLarge = errors.New("document too large")
	// ErrClientRegistrationRefused は、認可サーバーが登録を拒んだか、使えない資格情報を返したことを表す。
	ErrClientRegistrationRefused = errors.New("client registration refused")
)

// SubjectLifecycle は接続の本人の無効化と削除を保存する。
type SubjectLifecycle interface {
	Active(ctx context.Context, tenantID, userID string) (bool, error)
	Apply(ctx context.Context, tenantID, userID, status string, at time.Time) error
}

// ConnectorRepository はコネクタの保存先である。ClientSecret は平文で受け渡し、暗号化は実装が担う。
type ConnectorRepository interface {
	// Create は新しいコネクタを保存する。同じ識別子の行があれば失敗し、その行を変えない。
	Create(ctx context.Context, connector *upstreamoauthdomain.Connector) error
	// Update は connector.Version が保存の値と一致するときだけ更新する。一致しなければ ErrConnectorConflict を返す。
	Update(ctx context.Context, connector *upstreamoauthdomain.Connector) error
	Find(ctx context.Context, tenantID, id string) (*upstreamoauthdomain.Connector, error)
	List(ctx context.Context, tenantID string) ([]*upstreamoauthdomain.Connector, error)
	Delete(ctx context.Context, tenantID, id string) (bool, error)
}

// ConnectionRepository は接続の保存先である。トークンは平文で受け渡し、暗号化は実装が担う。
type ConnectionRepository interface {
	Find(ctx context.Context, tenantID, connectorID, userID string) (*upstreamoauthdomain.Connection, error)
	ListByUser(ctx context.Context, tenantID, userID string) ([]*upstreamoauthdomain.Connection, error)
	// ListUsages はテナントのすべての接続を、トークンを含めずに本人とコネクタの順に返す。
	ListUsages(ctx context.Context, tenantID string) ([]upstreamoauthdomain.ConnectionUsage, error)
	// SaveLinked は組の行を作るか、トークンと付与スコープを置き換えて active にする。利用者が新しく連携した結果なので、
	// 前のトークンは引き継がない。
	SaveLinked(ctx context.Context, connection *upstreamoauthdomain.Connection) error
	// AcquireRefreshLease は tokenVersion が一致し、リースが切れているときだけリースを取る。
	AcquireRefreshLease(ctx context.Context, tenantID, id string, tokenVersion int64, now, until time.Time) (bool, error)
	// ReleaseRefreshLease はトークンを変えずにリースを手放す。
	ReleaseRefreshLease(ctx context.Context, tenantID, id string, tokenVersion int64) error
	// StoreRefreshed は tokenVersion が一致するときだけトークンを置き換え、バージョンを進めてリースを手放す。
	StoreRefreshed(ctx context.Context, connection *upstreamoauthdomain.Connection, tokenVersion int64) (bool, error)
	// MarkReauthorizationRequired は tokenVersion が一致するときだけトークンを消して状態を変える。
	MarkReauthorizationRequired(ctx context.Context, tenantID, id string, tokenVersion int64, now time.Time) (bool, error)
	TouchLastUsed(ctx context.Context, tenantID, id string, now time.Time) error
	// Delete は行を消し、消した行を返す。行がなければ nil を返す。
	Delete(ctx context.Context, tenantID, connectorID, userID string) (*upstreamoauthdomain.Connection, error)
}

// AttemptStore は進行中の連携の保存先である。
type AttemptStore interface {
	// Replace は同じ本人とコネクタの進行中の連携を置き換える。始め直す前の state を無効にするため、前の値は
	// 引き継がない。now で期限切れの連携は片付けてよい。
	Replace(ctx context.Context, attempt *upstreamoauthdomain.ConnectionAttempt, now time.Time) error
	// Consume は一致する期限内の連携を原子的に消して返す。なければ nil を返す。
	Consume(ctx context.Context, tenantID, connectorID, userID string, stateHash []byte, now time.Time) (*upstreamoauthdomain.ConnectionAttempt, error)
}

// OAuthClient はトークンエンドポイントを呼ぶためのコネクタの設定である。
type OAuthClient struct {
	TokenEndpoint      string
	RevocationEndpoint string
	ClientID           string
	ClientSecret       string
	AuthMethod         upstreamoauthdomain.TokenEndpointAuthMethod
	// Resource はトークンの要求に付ける保護リソースである (RFC 8707)。空なら付けない。
	Resource string
}

// TokenResponse は上流のトークンの応答である。
type TokenResponse struct {
	AccessToken  string
	RefreshToken string
	Scopes       []string
	ExpiresIn    *time.Duration
}

// TokenEndpointError はトークンエンドポイントの拒否か不正な応答である。本文を持たない。
type TokenEndpointError struct {
	Status     int
	OAuthError string
}

func (e *TokenEndpointError) Error() string {
	return fmt.Sprintf("token endpoint refused: status %d, error %q", e.Status, e.OAuthError)
}

// OutboundRequest は上流へ送る要求である。
type OutboundRequest struct {
	Method      string
	URL         string
	Headers     map[string]string
	Body        []byte
	AccessToken string
}

// UpstreamClient は外向きの HTTP である。
type UpstreamClient interface {
	ExchangeCode(ctx context.Context, client OAuthClient, code, verifier, redirectURI string) (TokenResponse, error)
	Refresh(ctx context.Context, client OAuthClient, refreshToken string) (TokenResponse, error)
	Revoke(ctx context.Context, client OAuthClient, token, tokenTypeHint string) error
}

// ClientRegistration は RFC 7591 の登録の要求である。
type ClientRegistration struct {
	Endpoint, ClientName, RedirectURI string
	AuthMethod                        upstreamoauthdomain.TokenEndpointAuthMethod
}

// RegisteredClient は認可サーバーが発行した資格情報である。
type RegisteredClient struct{ ClientID, ClientSecret string }

// DiscoveryClient は検出と登録の外向きの HTTP である。資格情報を送らない。
type DiscoveryClient interface {
	// Probe は資格情報のない MCP の要求を送り、状態コードと WWW-Authenticate を返す。本文は読まない。
	Probe(ctx context.Context, url string) (status int, challenges []string, err error)
	// GetDocument は JSON の文書を取得する。上限を超える本文は ErrDocumentTooLarge で返す。
	GetDocument(ctx context.Context, url string) (status int, body []byte, err error)
	// RegisterClient は動的な登録を一度だけ要求する。拒否と、使えない応答は ErrClientRegistrationRefused で返す。
	RegisterClient(ctx context.Context, registration ClientRegistration) (RegisteredClient, error)
}

// McpUpstreamClient は本文を保持せずに応答を開く。受け取り側が閉じる。
type McpUpstreamClient interface {
	OpenMCP(ctx context.Context, request OutboundRequest) (*http.Response, error)
}
