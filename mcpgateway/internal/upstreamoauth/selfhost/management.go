package selfhost

import (
	"context"
	"errors"
	"time"

	"github.com/ambi/idmagic/mcpgateway/internal/shared/events"
	"github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth"
	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
	upstreamoauthports "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/ports"
	upstreamoauthusecases "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/usecases"
)

var (
	// ErrConnectorNotFound は、テナントにコネクタがないことを表す。
	ErrConnectorNotFound = upstreamoauthusecases.ErrConnectorNotFound
	// ErrConnectorConflict は、名前の重複か、読んだ後の変更を表す。
	ErrConnectorConflict = upstreamoauthports.ErrConnectorConflict
	// ErrInvalidConnector は、コネクタの定義が検証を通らないことを表す。
	ErrInvalidConnector = upstreamoauthdomain.ErrInvalidConnector
	// ErrInvalidDiscoveryTarget は、検出の宛先が HTTPS の公開 URL でないことを表す。
	ErrInvalidDiscoveryTarget = upstreamoauthusecases.ErrInvalidDiscoveryTarget
	// ErrAuthorizationServerChanged は、管理者が確かめた認可サーバーを再び検出できないことを表す。
	ErrAuthorizationServerChanged = upstreamoauthusecases.ErrAuthorizationServerChanged
	// ErrClientRegistrationFailed は、クライアントを自動で登録できないことを表す。
	ErrClientRegistrationFailed = upstreamoauthusecases.ErrClientRegistrationFailed
)

// ConnectorFields は、管理者が入力し、読み返せる項目である。
type ConnectorFields struct {
	Name                    string   `json:"name"`
	Status                  string   `json:"status"`
	AuthorizationEndpoint   string   `json:"authorization_endpoint"`
	TokenEndpoint           string   `json:"token_endpoint"`
	RevocationEndpoint      string   `json:"revocation_endpoint"`
	ClientID                string   `json:"client_id"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	AllowedScopes           []string `json:"allowed_scopes"`
}

// ConnectorDefinition は管理者が入力するコネクタである。ClientSecret が空の更新は、保存済みの値を保つ。
type ConnectorDefinition struct {
	ConnectorFields
	ClientSecret string `json:"client_secret,omitempty"`
}

// ConnectorView は保存済みのコネクタである。シークレットを持たない。
type ConnectorView struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
	ConnectorFields
	RegistrationMethod string `json:"registration_method"`
	// Issuer と Resource は、検出で登録したコネクタだけが持つ。
	Issuer   string `json:"issuer,omitempty"`
	Resource string `json:"resource,omitempty"`
}

// ConnectionUsage は、トークンを含まない接続の事実である。
type ConnectionUsage struct {
	ConnectorID, UserID string
	LastUsedAt          *time.Time
}

// Management はテナントのコネクタと接続の管理である。
type Management struct {
	tenant string
	// issuer はテナントの IdP の発行者で、screen は接続画面の URL である。
	issuer, screen string
	deps           upstreamoauthusecases.Deps
}

// NewManagement は一つのテナントに限った管理の操作を返す。
func NewManagement(module upstreamoauth.Module, tenant, issuer, screen string, emit func(events.Event)) Management {
	return Management{tenant: tenant, issuer: issuer, screen: screen, deps: upstreamoauthusecases.Deps{
		Connectors: module.Connectors, Connections: module.Connections, Attempts: module.Attempts, Upstream: module.Upstream, Discovery: module.Discovery, Emit: emit,
	}}
}

func connectorView(c *upstreamoauthdomain.Connector) ConnectorView {
	return ConnectorView{
		ID: c.ID, Version: c.Version,
		Name: c.Name, Status: string(c.Status), AuthorizationEndpoint: c.AuthorizationEndpoint, TokenEndpoint: c.TokenEndpoint,
		RevocationEndpoint: c.RevocationEndpoint, ClientID: c.ClientID, TokenEndpointAuthMethod: string(c.TokenEndpointAuthMethod),
		AllowedScopes: append([]string{}, c.AllowedScopes...), RegistrationMethod: string(c.RegistrationMethod), Issuer: c.Issuer, Resource: c.Resource,
	}
}

// Connectors はテナントのコネクタを名前の順に返す。
func (m Management) Connectors(ctx context.Context) ([]ConnectorView, error) {
	connectors, err := m.deps.Connectors.List(ctx, m.tenant)
	if err != nil {
		return nil, err
	}
	views := make([]ConnectorView, 0, len(connectors))
	for _, connector := range connectors {
		views = append(views, connectorView(connector))
	}
	return views, nil
}

// CreateConnector はコネクタを作る。
func (m Management) CreateConnector(ctx context.Context, in ConnectorDefinition) (ConnectorView, error) {
	created, err := upstreamoauthusecases.CreateConnector(ctx, m.deps, upstreamoauthdomain.Connector{
		TenantID: m.tenant, Name: in.Name, AuthorizationEndpoint: in.AuthorizationEndpoint, TokenEndpoint: in.TokenEndpoint,
		RevocationEndpoint: in.RevocationEndpoint, ClientID: in.ClientID, ClientSecret: in.ClientSecret,
		TokenEndpointAuthMethod: upstreamoauthdomain.TokenEndpointAuthMethod(in.TokenEndpointAuthMethod), AllowedScopes: in.AllowedScopes,
	})
	if err != nil {
		return ConnectorView{}, err
	}
	return connectorView(created), nil
}

// Discovery は検出の結果である。Server は認可サーバーを使えるときだけ、Failure は検出できないときだけ持つ。
type Discovery struct {
	Authentication string            `json:"authentication"`
	Server         *DiscoveredServer `json:"authorization_server,omitempty"`
	Failure        string            `json:"failure,omitempty"`
}

// DiscoveredServer は検出した認可サーバーである。
type DiscoveredServer struct {
	Issuer                string   `json:"issuer"`
	Resource              string   `json:"resource"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	RevocationEndpoint    string   `json:"revocation_endpoint,omitempty"`
	Scopes                []string `json:"scopes"`
	RegistrationMethod    string   `json:"registration_method"`
}

// Discover は接続先の認証と認可サーバーを検出する。何も保存しない (REQ-UPSTREAMOAUTH-020)。
func (m Management) Discover(ctx context.Context, target string) (Discovery, error) {
	found, err := upstreamoauthusecases.Discover(ctx, m.deps.Discovery, target, m.issuer)
	if err != nil {
		return Discovery{}, err
	}
	result := Discovery{Authentication: string(found.Authentication), Failure: string(found.Failure)}
	if found.Authentication == upstreamoauthdomain.AuthenticationIdmagicToken {
		result.Authentication = "tenant_token"
	}
	if server := found.Server; server != nil {
		result.Server = &DiscoveredServer{
			Issuer: server.Issuer, Resource: server.Resource, AuthorizationEndpoint: server.AuthorizationEndpoint, TokenEndpoint: server.TokenEndpoint,
			RevocationEndpoint: server.RevocationEndpoint, Scopes: server.Scopes, RegistrationMethod: string(server.Registration(m.screen)),
		}
	}
	return result, nil
}

// DiscoveredConnector は、検出した認可サーバーへの登録である。ClientID と ClientSecret を省くと自動で登録する。
type DiscoveredConnector struct {
	Name     string `json:"name"`
	Upstream string `json:"upstream"`
	// Issuer は管理者が検出の結果で確かめた発行者である。
	Issuer        string   `json:"issuer"`
	ClientID      string   `json:"client_id,omitempty"`
	ClientSecret  string   `json:"client_secret,omitempty"`
	AllowedScopes []string `json:"allowed_scopes"`
}

// CreateDiscoveredConnector は、確かめた発行者のままならコネクタを作る (REQ-UPSTREAMOAUTH-021)。
func (m Management) CreateDiscoveredConnector(ctx context.Context, in DiscoveredConnector) (ConnectorView, error) {
	created, err := upstreamoauthusecases.CreateDiscoveredConnector(ctx, m.deps, upstreamoauthusecases.DiscoveredConnectorInput{
		TenantID: m.tenant, TenantIssuer: m.issuer, ClientURLs: connectionURLs(m.screen), Name: in.Name, UpstreamURL: in.Upstream,
		ConfirmedIssuer: in.Issuer, ClientID: in.ClientID, ClientSecret: in.ClientSecret, AllowedScopes: in.AllowedScopes,
	})
	if err != nil {
		return ConnectorView{}, err
	}
	return connectorView(created), nil
}

// UpdateConnector は、読んだ版のままなら定義を置き換える。
func (m Management) UpdateConnector(ctx context.Context, id string, version int64, in ConnectorDefinition) (ConnectorView, error) {
	status, method := upstreamoauthdomain.ConnectorStatus(in.Status), upstreamoauthdomain.TokenEndpointAuthMethod(in.TokenEndpointAuthMethod)
	changes := upstreamoauthusecases.ConnectorChanges{
		Name: &in.Name, Status: &status, AuthorizationEndpoint: &in.AuthorizationEndpoint, TokenEndpoint: &in.TokenEndpoint,
		RevocationEndpoint: &in.RevocationEndpoint, ClientID: &in.ClientID, TokenEndpointAuthMethod: &method, AllowedScopes: &in.AllowedScopes,
		ExpectedVersion: &version,
	}
	if in.ClientSecret != "" {
		changes.ClientSecret = &in.ClientSecret
	}
	updated, err := upstreamoauthusecases.UpdateConnector(ctx, m.deps, m.tenant, id, changes)
	if err != nil {
		return ConnectorView{}, err
	}
	return connectorView(updated), nil
}

// DeleteConnector はコネクタと、その接続を消す。
func (m Management) DeleteConnector(ctx context.Context, id string) error {
	return upstreamoauthusecases.DeleteConnector(ctx, m.deps, m.tenant, id)
}

// Connections はテナントの接続を、本人とコネクタの順に返す。
func (m Management) Connections(ctx context.Context) ([]ConnectionUsage, error) {
	usages, err := m.deps.Connections.ListUsages(ctx, m.tenant)
	if err != nil {
		return nil, err
	}
	result := make([]ConnectionUsage, 0, len(usages))
	for _, usage := range usages {
		result = append(result, ConnectionUsage(usage))
	}
	return result, nil
}

// DeleteConnections は本人の接続をすべて解除し、解除した数を返す。
func (m Management) DeleteConnections(ctx context.Context, userID string) (int, error) {
	connections, err := m.deps.Connections.ListByUser(ctx, m.tenant, userID)
	if err != nil {
		return 0, err
	}
	deleted := 0
	for _, connection := range connections {
		err := upstreamoauthusecases.Unlink(ctx, m.deps, m.tenant, connection.ConnectorID, userID)
		if errors.Is(err, upstreamoauthusecases.ErrConnectionNotFound) {
			continue
		}
		if err != nil {
			return deleted, err
		}
		deleted++
	}
	return deleted, nil
}
