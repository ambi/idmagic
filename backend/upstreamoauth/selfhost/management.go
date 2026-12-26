package selfhost

import (
	"context"
	"errors"
	"time"

	"github.com/ambi/idmagic/backend/shared/spec"
	"github.com/ambi/idmagic/backend/upstreamoauth"
	upstreamoauthdomain "github.com/ambi/idmagic/backend/upstreamoauth/internal/domain"
	upstreamoauthports "github.com/ambi/idmagic/backend/upstreamoauth/internal/ports"
	upstreamoauthusecases "github.com/ambi/idmagic/backend/upstreamoauth/internal/usecases"
)

var (
	// ErrConnectorNotFound は、テナントにコネクタがないことを表す。
	ErrConnectorNotFound = upstreamoauthusecases.ErrConnectorNotFound
	// ErrConnectorConflict は、名前の重複か、読んだ後の変更を表す。
	ErrConnectorConflict = upstreamoauthports.ErrConnectorConflict
	// ErrInvalidConnector は、コネクタの定義が検証を通らないことを表す。
	ErrInvalidConnector = upstreamoauthdomain.ErrInvalidConnector
)

// ConnectorDefinition は管理者が入力するコネクタである。ClientSecret が空の更新は、保存済みの値を保つ。
type ConnectorDefinition struct {
	Name                    string   `json:"name"`
	Status                  string   `json:"status"`
	AuthorizationEndpoint   string   `json:"authorization_endpoint"`
	TokenEndpoint           string   `json:"token_endpoint"`
	RevocationEndpoint      string   `json:"revocation_endpoint"`
	ClientID                string   `json:"client_id"`
	ClientSecret            string   `json:"client_secret,omitempty"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
	AllowedScopes           []string `json:"allowed_scopes"`
}

// ConnectorView は保存済みのコネクタである。シークレットを含めない。
type ConnectorView struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
	ConnectorDefinition
}

// ConnectionUsage は、トークンを含まない接続の事実である。
type ConnectionUsage struct {
	ConnectorID, UserID string
	LastUsedAt          *time.Time
}

// Management はテナントのコネクタと接続の管理である。
type Management struct {
	tenant string
	deps   upstreamoauthusecases.Deps
}

// NewManagement は一つのテナントに限った管理の操作を返す。
func NewManagement(module upstreamoauth.Module, tenant string, emit func(spec.DomainEvent)) Management {
	return Management{tenant: tenant, deps: upstreamoauthusecases.Deps{
		Connectors: module.Connectors, Connections: module.Connections, Attempts: module.Attempts, Upstream: module.Upstream, Emit: emit,
	}}
}

func connectorView(c *upstreamoauthdomain.Connector) ConnectorView {
	return ConnectorView{
		ID: c.ID, Version: c.Version,
		Name: c.Name, Status: string(c.Status), AuthorizationEndpoint: c.AuthorizationEndpoint, TokenEndpoint: c.TokenEndpoint,
		RevocationEndpoint: c.RevocationEndpoint, ClientID: c.ClientID, TokenEndpointAuthMethod: string(c.TokenEndpointAuthMethod),
		AllowedScopes: append([]string{}, c.AllowedScopes...),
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
