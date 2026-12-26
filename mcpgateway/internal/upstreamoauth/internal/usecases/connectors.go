package usecases

import (
	"context"
	"uuid"

	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
	upstreamoauthports "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/ports"
)

// CreateConnector はコネクタを作る (REQ-UPSTREAMOAUTH-001)。
func CreateConnector(ctx context.Context, deps Deps, connector upstreamoauthdomain.Connector) (*upstreamoauthdomain.Connector, error) {
	connector.ID = uuid.NewV4().String()
	connector.RegistrationMethod = upstreamoauthdomain.RegistrationManual
	if connector.TokenEndpointAuthMethod == "" {
		connector.TokenEndpointAuthMethod = upstreamoauthdomain.AuthMethodClientSecretBasic
	}
	return saveNewConnector(ctx, deps, connector)
}

func saveNewConnector(ctx context.Context, deps Deps, connector upstreamoauthdomain.Connector) (*upstreamoauthdomain.Connector, error) {
	now := deps.now()
	connector.Status = upstreamoauthdomain.ConnectorActive
	connector.Version, connector.CreatedAt, connector.UpdatedAt = 1, now, now
	if err := connector.Validate(); err != nil {
		return nil, err
	}
	if err := deps.Connectors.Create(ctx, &connector); err != nil {
		return nil, err
	}
	deps.emit(&upstreamoauthdomain.UpstreamOAuthConnectorCreated{At: now, TenantID: connector.TenantID, ConnectorID: connector.ID})
	return &connector, nil
}

// ConnectorChanges はコネクタの更新である。nil の項目は保存の値を維持する。
type ConnectorChanges struct {
	Name, AuthorizationEndpoint, TokenEndpoint, RevocationEndpoint, ClientID, ClientSecret *string
	Status                                                                                 *upstreamoauthdomain.ConnectorStatus
	TokenEndpointAuthMethod                                                                *upstreamoauthdomain.TokenEndpointAuthMethod
	AllowedScopes                                                                          *[]string
	// ExpectedVersion は呼び出し元が読んだ版で、保存の値と異なれば ErrConnectorConflict で拒む。nil なら照合しない。
	ExpectedVersion *int64
}

func (c ConnectorChanges) apply(connector *upstreamoauthdomain.Connector) {
	assign(&connector.Name, c.Name)
	assign(&connector.AuthorizationEndpoint, c.AuthorizationEndpoint)
	assign(&connector.TokenEndpoint, c.TokenEndpoint)
	assign(&connector.RevocationEndpoint, c.RevocationEndpoint)
	assign(&connector.ClientID, c.ClientID)
	assign(&connector.ClientSecret, c.ClientSecret)
	assign(&connector.Status, c.Status)
	assign(&connector.TokenEndpointAuthMethod, c.TokenEndpointAuthMethod)
	assign(&connector.AllowedScopes, c.AllowedScopes)
}

func assign[T any](destination, value *T) {
	if value != nil {
		*destination = *value
	}
}

// UpdateConnector はコネクタを更新する (REQ-UPSTREAMOAUTH-001、REQ-UPSTREAMOAUTH-002)。
func UpdateConnector(ctx context.Context, deps Deps, tenantID, id string, changes ConnectorChanges) (*upstreamoauthdomain.Connector, error) {
	connector, err := GetConnector(ctx, deps, tenantID, id)
	if err != nil {
		return nil, err
	}
	if changes.ExpectedVersion != nil && *changes.ExpectedVersion != connector.Version {
		return nil, upstreamoauthports.ErrConnectorConflict
	}
	stored := *connector
	changes.apply(connector)
	if !stored.AcceptsUpdate(*connector) {
		return nil, upstreamoauthdomain.ErrInvalidConnector
	}
	connector.UpdatedAt = deps.now()
	if err := connector.Validate(); err != nil {
		return nil, err
	}
	if err := deps.Connectors.Update(ctx, connector); err != nil {
		return nil, err
	}
	deps.emit(&upstreamoauthdomain.UpstreamOAuthConnectorUpdated{At: connector.UpdatedAt, TenantID: tenantID, ConnectorID: id, Status: connector.Status})
	return connector, nil
}

// GetConnector は自テナントのコネクタを返す。
func GetConnector(ctx context.Context, deps Deps, tenantID, id string) (*upstreamoauthdomain.Connector, error) {
	connector, err := deps.Connectors.Find(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if connector == nil {
		return nil, ErrConnectorNotFound
	}
	return connector, nil
}

// DeleteConnector はコネクタを消す。接続と進行中の連携も消える (REQ-UPSTREAMOAUTH-002)。
func DeleteConnector(ctx context.Context, deps Deps, tenantID, id string) error {
	deleted, err := deps.Connectors.Delete(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if !deleted {
		return ErrConnectorNotFound
	}
	deps.emit(&upstreamoauthdomain.UpstreamOAuthConnectorDeleted{At: deps.now(), TenantID: tenantID, ConnectorID: id})
	return nil
}

func oauthClient(connector *upstreamoauthdomain.Connector) oauthClientConfig {
	return oauthClientConfig{
		TokenEndpoint: connector.TokenEndpoint, RevocationEndpoint: connector.RevocationEndpoint,
		ClientID: connector.ClientID, ClientSecret: connector.ClientSecret, AuthMethod: connector.TokenEndpointAuthMethod,
		Resource: connector.Resource,
	}
}
