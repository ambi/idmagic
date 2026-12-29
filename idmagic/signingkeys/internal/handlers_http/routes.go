// Package http owns SigningKeys HTTP bindings while preserving existing paths.
package handlers_http

import (
	"context"
	"net/http"
	"sync"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	signingports "github.com/ambi/idmagic/idmagic/signingkeys/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/labstack/echo/v5"
)

type Deps struct {
	support.Deps
	*support.Authenticator
	KeyStore   signingports.KeyStore
	TenantRepo tenantports.TenantRepository
}

var jwksCache sync.Map

func RegisterRoutes(g *echo.Group, d Deps) {
	g.GET("/jwks", d.handleJWKS)
	g.GET("/api/admin/v1/keys", d.handleListAdminKeys)
	g.GET("/api/admin/v1/keys/health", d.handleListTenantKeyHealth)
	g.GET("/api/admin/v1/keys/:kid", d.handleGetAdminKey)
	g.POST("/api/admin/v1/keys/rotate", d.handleRotateTenantKey)
	g.POST("/api/admin/v1/keys/:kid/disable", d.handleDisableTenantKey)
}

func (d Deps) handleJWKS(c *echo.Context) error {
	tenantID := support.RequestTenantID(c)
	keys, err := publicKeys(c.Request().Context(), d.KeyStore)
	if err != nil {
		if cachedKeys, ok := jwksCache.Load(tenantID); ok {
			if keysList, ok := cachedKeys.([]map[string]any); ok {
				return c.JSON(http.StatusOK, map[string]any{"keys": keysList})
			}
		}
		return err
	}
	jwks := make([]map[string]any, 0, len(keys))
	for _, key := range keys {
		jwks = append(jwks, key.PublicJWK)
	}
	jwksCache.Store(tenantID, jwks)
	return c.JSON(http.StatusOK, map[string]any{"keys": jwks})
}

// publicKeys は JWKS に載せる用途の鍵を集める (REQ-SIGNINGKEYS-013)。
func publicKeys(ctx context.Context, store signingports.KeyStore) ([]*signingdomain.SigningKey, error) {
	now := clock.Now()
	keys, err := store.ListPublicKeys(ctx, now)
	if err != nil {
		return nil, err
	}
	for _, usage := range []signingdomain.KeyUsage{signingdomain.KeyUsageIdJagSigning, signingdomain.KeyUsageOIDCSigning, signingdomain.KeyUsageSsfSigning} {
		additional, err := store.ListPublicKeys(signingports.WithKeyUsage(ctx, usage), now)
		if err != nil {
			return nil, err
		}
		keys = append(keys, additional...)
	}
	return keys, nil
}
