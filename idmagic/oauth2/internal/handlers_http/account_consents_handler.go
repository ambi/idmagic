// /api/account/v1/consents — エンドユーザー自身の接続済みアプリ (Consent) の参照と取り消し
// (self-service)。
package handlers_http

import (
	"slices"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	consentusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/consent/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type accountConsentResponse struct {
	ClientID   string                   `json:"client_id"`
	ClientName string                   `json:"client_name"`
	Scopes     []string                 `json:"scopes"`
	State      oauthdomain.ConsentState `json:"state"`
	GrantedAt  time.Time                `json:"granted_at"`
	ExpiresAt  time.Time                `json:"expires_at"`
}

func toAccountConsentResponse(consent *oauthdomain.Consent, clientName string) accountConsentResponse {
	return accountConsentResponse{
		ClientID: consent.ClientID, ClientName: clientName,
		Scopes: slices.Clone(consent.Scopes), State: consent.State,
		GrantedAt: consent.GrantedAt, ExpiresAt: consent.ExpiresAt,
	}
}

// accountConsents は本人の操作に使う同意の usecase である。
func (d Deps) accountConsents() consentusecases.AccountConsents {
	return consentusecases.AccountConsents{ConsentRepo: d.ConsentRepo, Emit: d.Emit, QuotaRepo: d.QuotaRepo, RefreshTokens: d.RefreshStore}
}

func (d Deps) handleListMyConsents(c *echo.Context) error {
	r := contract.ListMyConsents{}
	sub, err := d.requireAccountSub(c)
	if err != nil {
		return contract.RefuseAccount(c, err, r)
	}
	ctx := c.Request().Context()
	consents, err := d.accountConsents().ListGranted(ctx, sub, clock.Now())
	if err != nil {
		return err
	}
	clientIDs := make([]string, len(consents))
	for i, consent := range consents {
		clientIDs[i] = consent.ClientID
	}
	names := d.ClientDisplayNameResolver.ResolveAll(ctx, support.RequestTenantID(c), clientIDs)
	response := make([]accountConsentResponse, len(consents))
	for i, consent := range consents {
		response[i] = toAccountConsentResponse(consent, names[consent.ClientID])
	}
	return r.Status200(c, contract.JSON(map[string]any{"consents": response}))
}

func (d Deps) handleRevokeMyConsent(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.RevokeMyConsent{}
	sub, err := d.requireAccountSub(c)
	if err != nil {
		return contract.RefuseAccount(c, err, r)
	}
	// 操作者も対象も自分の sub に固定する。URL の client_id 以外は信用しない。
	err = d.accountConsents().Revoke(c.Request().Context(), sub, support.PathParam(c, "client_id"), clock.Now())
	if body, ok := consentMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

// requireAccountSub は認証済みの本人の sub を返す。認証が完了していなければ
// support.ErrAdminAuthenticationRequired を返す。
func (d Deps) requireAccountSub(c *echo.Context) (string, error) {
	authn, err := d.ResolveAuthentication(c)
	if err != nil {
		return "", err
	}
	if authn == nil || authn.AuthenticationPending {
		return "", support.ErrAdminAuthenticationRequired
	}
	return authn.UserID, nil
}
