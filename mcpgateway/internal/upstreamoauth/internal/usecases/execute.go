package usecases

import (
	"context"
	"errors"
	"net/url"

	upstreamoauthdomain "github.com/ambi/idmagic/mcpgateway/internal/upstreamoauth/internal/domain"
)

// ExecuteInput は代理実行の入力である。URL は、呼び出し元の Gateway が登録した上流から決めた送信先である
// (REQ-UPSTREAMOAUTH-016)。
type ExecuteInput struct {
	TenantID, ConnectorID, Method, URL string
	Headers                            map[string]string
	Body                               []byte
}

func authorize(
	ctx context.Context, deps Deps, in ExecuteInput, token upstreamoauthdomain.CallerToken, target *url.URL, refusal string,
) (*upstreamoauthdomain.Connector, error) {
	deny := func(reason string, err error) (*upstreamoauthdomain.Connector, error) {
		deps.emit(&upstreamoauthdomain.UpstreamOAuthExecutionDenied{
			At: deps.now(), TenantID: in.TenantID, ConnectorID: in.ConnectorID,
			UserID: token.Subject, AgentID: token.ActingAgent(), Reason: reason,
		})
		return nil, err
	}
	if refusal != "" {
		return deny(refusal, ErrAccessDenied)
	}
	connector, err := activeConnector(ctx, deps, in.TenantID, in.ConnectorID)
	if errors.Is(err, ErrConnectorNotFound) {
		return deny("connector_unavailable", err)
	}
	if err != nil {
		return nil, ErrTemporarilyUnavailable
	}
	if !connector.Covers(target) {
		return deny("resource_mismatch", ErrAccessDenied)
	}
	connection, err := deps.Connections.Find(ctx, in.TenantID, in.ConnectorID, token.Subject)
	if err != nil {
		return nil, ErrTemporarilyUnavailable
	}
	switch {
	case connection == nil:
		return deny("connection_not_found", ErrConnectionNotFound)
	case connection.Status != upstreamoauthdomain.ConnectionActive:
		return deny("connection_reauthorization_required", ErrReauthorizationRequired)
	}
	return connector, nil
}

func translateRefreshError(err error) error {
	switch {
	case errors.Is(err, ErrReauthorizationRequired), errors.Is(err, ErrConnectionNotFound), errors.Is(err, ErrTemporarilyUnavailable):
		return err
	default:
		return ErrTemporarilyUnavailable
	}
}
