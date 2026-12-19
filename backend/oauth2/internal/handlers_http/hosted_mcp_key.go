package handlers_http

import (
	"context"
	"errors"
	"time"

	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"
	signingports "github.com/ambi/idmagic/backend/signingkeys/ports"
)

// provisionMcpGatewayKey は、マネージド型のGatewayを保存する前に、その登録の鍵の集合を始める
// (REQ-SIGNINGKEYS-016)。作成済みなら同じ鍵を使う。
func (d Deps) provisionMcpGatewayKey(ctx context.Context, gatewayID string) error {
	_, err := d.loadMcpGatewayKey(ctx, gatewayID, true)
	return err
}

// mcpGatewayKey は、作成済みのGatewayの鍵を読む。鍵を作らない。
func (d Deps) mcpGatewayKey(ctx context.Context, gatewayID string) (*signingdomain.SigningKey, error) {
	return d.loadMcpGatewayKey(ctx, gatewayID, false)
}

func (d Deps) loadMcpGatewayKey(ctx context.Context, gatewayID string, provision bool) (*signingdomain.SigningKey, error) {
	ctx = signingports.WithKeyScope(signingports.WithKeyUsage(ctx, signingdomain.KeyUsageMcpGatewayDPoP), gatewayID)
	if d.KeyStore == nil || !d.KeyStore.Healthy(ctx) {
		return nil, errors.New("gateway key provider is unavailable")
	}
	load := d.KeyStore.GetActiveKey
	if provision {
		load = d.KeyStore.Provision
	}
	key, err := load(ctx, time.Now().UTC())
	if err != nil {
		return nil, err
	}
	if key == nil || key.Usage != signingdomain.KeyUsageMcpGatewayDPoP || key.ScopeID != gatewayID {
		return nil, errors.New("gateway key has the wrong purpose or scope")
	}
	if _, err := tokens_jose.ValidatePublicSigningJWK(key.PublicJWK); err != nil {
		return nil, err
	}
	return key, nil
}
