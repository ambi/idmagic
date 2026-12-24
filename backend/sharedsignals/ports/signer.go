package ports

import "context"

// SecurityEventTokenSigner は SET のクレームを、テナントの ssf_signing の有効な鍵で署名し、
// compact serialization の JWT を返す。
type SecurityEventTokenSigner interface {
	Sign(ctx context.Context, tenantID string, claims map[string]any) (compact string, err error)
}
