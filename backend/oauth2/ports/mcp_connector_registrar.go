package ports

import (
	"context"
	"errors"
)

var (
	// ErrMcpConnectorInvalid は、コネクタの定義がコネクタの所有者の検証を通らないことを表す。
	ErrMcpConnectorInvalid = errors.New("MCP connector definition is invalid")
	// ErrMcpConnectorConflict は、同じテナントのコネクタと名前が重なることを表す。
	ErrMcpConnectorConflict = errors.New("MCP connector conflicts with an existing one")
	// ErrMcpAuthorizationServerChanged は、管理者が確かめた認可サーバーを再び検出できないことを表す。
	ErrMcpAuthorizationServerChanged = errors.New("MCP authorization server changed")
	// ErrMcpClientRegistrationFailed は、認可サーバーへクライアントを自動で登録できないことを表す。
	ErrMcpClientRegistrationFailed = errors.New("MCP client registration failed")
)

// McpConnectorDefinition は、中継の登録と同時に作る上流 OAuth のコネクタの定義である。
type McpConnectorDefinition struct {
	TenantID, Name                                           string
	AuthorizationEndpoint, TokenEndpoint, RevocationEndpoint string
	ClientID, ClientSecret, TokenEndpointAuthMethod          string
	AllowedScopes                                            []string
}

// McpDiscoveredConnectorDefinition は、検出した認可サーバーに登録するコネクタの定義である。ClientID と
// ClientSecret が両方とも空なら、所有者が自動で登録する。
type McpDiscoveredConnectorDefinition struct {
	TenantID, TenantIssuer, Name, UpstreamURL string
	// ConfirmedIssuer は、管理者が検出の結果で確かめた認可サーバーの発行者である。
	ConfirmedIssuer        string
	ClientID, ClientSecret string
	AllowedScopes          []string
}

// McpConnectorRegistrar は、中継の登録のためにコネクタを作り、登録が失敗したときに消す (REQ-OAUTH2-140)。
// コネクタの検証と保存は所有者が行う。
type McpConnectorRegistrar interface {
	CreateConnector(ctx context.Context, definition McpConnectorDefinition) (connectorID string, err error)
	CreateDiscoveredConnector(ctx context.Context, definition McpDiscoveredConnectorDefinition) (connectorID string, err error)
	DeleteConnector(ctx context.Context, tenantID, connectorID string) error
}
