package handlers_http

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"

	consentusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/consent/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type adminConsentResponse struct {
	UserID            string                   `json:"user_id"`
	PreferredUsername string                   `json:"preferred_username,omitempty"`
	ClientID          string                   `json:"client_id"`
	ClientName        string                   `json:"client_name"`
	Scopes            []string                 `json:"scopes"`
	State             oauthdomain.ConsentState `json:"state"`
	GrantedAt         time.Time                `json:"granted_at"`
	ExpiresAt         time.Time                `json:"expires_at"`
	RevokedAt         *time.Time               `json:"revoked_at,omitempty"`
}

const (
	listAdminConsentsQuery        = "ListAdminConsents"
	listAdminConsentsDefaultLimit = support.DefaultPageLimit
	listAdminConsentsMaxLimit     = support.MaxPageLimit
)

func (d Deps) handleListAdminConsents(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, listAdminConsentsQuery, listAdminConsentsDefaultLimit, listAdminConsentsMaxLimit)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	var consents []*oauthdomain.Consent
	if page.Direction == support.PageBackward {
		consents, err = consentusecases.ListConsentsBefore(ctx, d.ConsentDeps(), page.AfterPrimary, page.AfterID, page.Limit+1)
	} else {
		consents, err = consentusecases.ListConsents(ctx, d.ConsentDeps(), page.AfterPrimary, page.AfterID, page.Limit+1)
	}
	if err != nil {
		return err
	}
	consents, hasPrevious, hasNext := support.TrimPage(consents, page)
	clientIDs := make([]string, len(consents))
	for i, consent := range consents {
		clientIDs[i] = consent.ClientID
	}
	clientNames := d.ClientDisplayNameResolver.ResolveAll(ctx, tenantID, clientIDs)
	usernames := map[string]string{}
	now := clock.Now()
	response := make([]adminConsentResponse, len(consents))
	for i, consent := range consents {
		response[i] = toAdminConsentResponse(
			consent, clientNames[consent.ClientID], d.resolveUsername(ctx, usernames, consent.UserID), now,
		)
	}
	if len(consents) > 0 {
		first := consents[0]
		last := consents[len(consents)-1]
		if err := support.SetPageLinks(c, d.PaginationCodec, d.Issuer, tenantID, listAdminConsentsQuery,
			first.UserID, first.ClientID, last.UserID, last.ClientID, hasPrevious, hasNext); err != nil {
			return err
		}
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"consents": response})
}

func (d Deps) handleGetAdminConsent(c *echo.Context) error {
	r := contract.GetAdminConsent{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	ctx := c.Request().Context()
	consent, err := consentusecases.GetConsent(
		ctx, d.ConsentDeps(), c.Param("sub"), support.PathParam(c, "client_id"),
	)
	if body, ok := consentMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	clientName := d.ClientDisplayNameResolver.Resolve(ctx, support.RequestTenantID(c), consent.ClientID)
	response := toAdminConsentResponse(consent, clientName, d.resolveUsername(ctx, map[string]string{}, consent.UserID), clock.Now())
	return r.Status200(c, contract.JSON(response))
}

// resolveUsername は user_id を preferred_username へ解決し、結果を cache に丸める。
// User が見つからない / エラー時は空文字を返し、応答では省略される。
func (d Deps) resolveUsername(ctx context.Context, cache map[string]string, userID string) string {
	if name, ok := cache[userID]; ok {
		return name
	}
	name := ""
	if d.UserRepo != nil {
		if user, err := d.UserRepo.FindBySub(ctx, userID); err == nil && user != nil {
			name = user.PreferredUsername
		}
	}
	cache[userID] = name
	return name
}

func (d Deps) handleRevokeAdminConsent(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.RevokeAdminConsent{}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	err = consentusecases.RevokeConsent(
		c.Request().Context(), d.ConsentDeps(), actor.ID,
		c.Param("sub"), support.PathParam(c, "client_id"), clock.Now(),
	)
	if body, ok := consentMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func toAdminConsentResponse(consent *oauthdomain.Consent, clientName, preferredUsername string, now time.Time) adminConsentResponse {
	return adminConsentResponse{
		UserID: consent.UserID, PreferredUsername: preferredUsername,
		ClientID: consent.ClientID, ClientName: clientName,
		Scopes: slices.Clone(consent.Scopes), State: consent.StateAt(now),
		GrantedAt: consent.GrantedAt, ExpiresAt: consent.ExpiresAt, RevokedAt: consent.RevokedAt,
	}
}

// consentMissing は、対象の同意がなければ consent_not_found の本文を返す。
func consentMissing(err error) (contract.Body, bool) {
	if errors.Is(err, consentusecases.ErrConsentNotFound) {
		return contract.Problem("consent_not_found", "The consent record does not exist."), true
	}
	return contract.Body{}, false
}
