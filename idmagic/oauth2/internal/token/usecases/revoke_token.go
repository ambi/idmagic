// /revoke (RFC 7009)
package usecases

import (
	"context"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type RevokeDeps struct {
	RefreshStore        oauthports.RefreshTokenStore
	Introspector        oauthports.TokenIntrospector
	AccessTokenDenylist oauthports.AccessTokenDenylist
	Emit                func(spec.DomainEvent)
	ManagedTokenRevoker ManagedTokenRevoker
}

type ManagedTokenRevoker interface {
	RevokeByJTI(ctx context.Context, tenantID, jti string, at time.Time) error
}

func RevokeToken(ctx context.Context, deps RevokeDeps, clientID, token string, now time.Time) error {
	if now.IsZero() {
		now = clock.Now()
	}
	hash := oauthdomain.HashRefreshToken(token)
	rec, err := deps.RefreshStore.FindByHash(ctx, hash)
	if err != nil {
		return err
	}
	if rec == nil {
		return revokeAccessToken(ctx, deps, clientID, token, now)
	}
	if rec.TenantID != tenantports.TenantID(ctx) || rec.ClientID != clientID {
		// RFC 7009 §2.2: 所有者でない要求も 200 OK no-op
		return nil
	}
	revokedIDs, err := deps.RefreshStore.RevokeFamily(ctx, rec.FamilyID)
	if err != nil {
		return err
	}
	for _, tokenID := range revokedIDs {
		emit(deps.Emit, &oauthdomain.TokenRevoked{At: now, TenantID: rec.TenantID, TokenType: "refresh_token", TokenID: tokenID, Reason: "client_initiated"})
	}
	return nil
}

// RevokeTokensBySid は sid (OIDC session id) を共有する全 family/client の
// RefreshTokenRecord を一括で失効させる。LoginSession revoke から呼ばれ、
// RevokeBySid の UPDATE ... WHERE sid = $1 相当により再実行しても idempotent。
func RevokeTokensBySid(ctx context.Context, deps RevokeDeps, sid string, now time.Time) error {
	if sid == "" {
		return nil
	}
	return deps.RefreshStore.RevokeBySid(ctx, sid)
}

// SessionTokenRevoker は、ログインセッションの失効に合わせて、その sid に結び付いたトークンを
// 失効させる。Authentication が要求するポートを、型を import せずに満たす。RefreshStore を
// 結ばない組み立てでは何もしない。
type SessionTokenRevoker struct{ RefreshStore oauthports.RefreshTokenStore }

func (r SessionTokenRevoker) RevokeTokensBySid(ctx context.Context, sid string) error {
	if r.RefreshStore == nil {
		return nil
	}
	return RevokeTokensBySid(ctx, RevokeDeps{RefreshStore: r.RefreshStore}, sid, clock.Now())
}

func revokeAccessToken(
	ctx context.Context,
	deps RevokeDeps,
	clientID, token string,
	now time.Time,
) error {
	if deps.Introspector == nil || deps.AccessTokenDenylist == nil {
		return nil
	}
	result, err := deps.Introspector.IntrospectAccessToken(ctx, token)
	if err != nil || !result.Active || result.JTI == "" || result.ClientID != clientID {
		return nil //nolint:nilerr // RFC 7009 requires invalid or unknown tokens to be a successful no-op.
	}
	if result.Managed && deps.ManagedTokenRevoker != nil {
		if err := deps.ManagedTokenRevoker.RevokeByJTI(ctx, tenantports.TenantID(ctx), result.JTI, now); err != nil {
			return err
		}
	}
	if err := deps.AccessTokenDenylist.Add(ctx, result.JTI, time.Unix(result.Exp, 0)); err != nil {
		return err
	}
	emit(deps.Emit, &oauthdomain.TokenRevoked{
		At: now, TenantID: tenantports.TenantID(ctx), TokenType: "access_token", TokenID: result.JTI, Reason: "client_initiated",
	})
	return nil
}
