package handlers_http

import (
	"cmp"
	"io"
	"net/http"
	"time"

	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"

	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	samltoken "github.com/ambi/idmagic/idmagic/shared/security/tokens_saml"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wstrust "github.com/ambi/idmagic/idmagic/wsfederation/internal/requests_wstrust"
	wsfedusecases "github.com/ambi/idmagic/idmagic/wsfederation/internal/usecases"

	"github.com/labstack/echo/v5"
)

func (d Deps) handleWsTrustUsernameMixed(c *echo.Context) error {
	now := clock.Now()
	tenantID := support.RequestTenantID(c)
	body, err := io.ReadAll(io.LimitReader(c.Request().Body, 1<<20))
	if err != nil {
		return err
	}
	rst, err := wstrust.ParseRST(body, now)
	if err != nil {
		d.emit(&wsfeddomain.WsTrustTokenRejected{At: now, TenantID: tenantID, Reason: err.Error()})
		return c.String(http.StatusBadRequest, err.Error())
	}
	expectedTo := d.federationEndpoints(c).ActiveURL
	if rst.To != expectedTo {
		d.emit(&wsfeddomain.WsTrustTokenRejected{At: now, TenantID: tenantID, AppliesTo: rst.AppliesTo, Reason: "To does not match active STS endpoint"})
		return c.String(http.StatusBadRequest, "To does not match active STS endpoint")
	}
	if ok, err := d.recordWsTrustMessageID(c, rst.MessageID, now); err != nil {
		return err
	} else if !ok {
		d.emit(&wsfeddomain.WsTrustTokenRejected{At: now, TenantID: tenantID, AppliesTo: rst.AppliesTo, Reason: "replayed MessageID"})
		return c.String(http.StatusBadRequest, "replayed MessageID")
	}

	rp, err := wsfedusecases.FindRelyingParty(c.Request().Context(), d.WsFedRPRepo, tenantID, c.Param("application_id"), rst.AppliesTo)
	if err != nil {
		return err
	}
	if rp == nil {
		d.emit(&wsfeddomain.WsTrustTokenRejected{At: now, TenantID: tenantID, AppliesTo: rst.AppliesTo, Reason: "unknown relying party"})
		return c.String(http.StatusBadRequest, "unknown relying party")
	}
	clientIP := c.RealIP()
	var identifier *passwordports.DirectoryIdentifier
	if rp.UsernameTokenIdentifier != nil {
		identifier = &passwordports.DirectoryIdentifier{AttributeKey: rp.UsernameTokenIdentifier.AttributeKey, ConnectorID: rp.UsernameTokenIdentifier.ConnectorID}
	}
	authenticated, err := d.Passwords.AuthenticatePassword(c.Request().Context(), signinports.PasswordAttempt{
		Username: rst.Username, Password: rst.Password, ClientIP: clientIP, UserAgent: c.Request().UserAgent(),
		Identifier: identifier,
	})
	if err != nil {
		return err
	}
	if authenticated.Refusal != signinports.PasswordRefusalNone {
		d.emit(&wsfeddomain.WsTrustTokenRejected{At: now, TenantID: tenantID, AppliesTo: rst.AppliesTo, Reason: string(authenticated.Refusal)})
		return c.String(http.StatusUnauthorized, "invalid credentials")
	}
	if authenticated.PasswordChangeRequired {
		// WS-Trust には変更の画面がないので、変更を求めている資格情報でトークンを作らない。
		d.emit(&wsfeddomain.WsTrustTokenRejected{At: now, TenantID: tenantID, AppliesTo: rst.AppliesTo, Reason: "password change required"})
		return c.String(http.StatusForbidden, "password change required")
	}
	user := authenticated.User
	current, err := wsfedusecases.FindRelyingParty(c.Request().Context(), d.WsFedRPRepo, tenantID, c.Param("application_id"), rst.AppliesTo)
	if err != nil {
		return err
	}
	if current == nil || !sameUsernameTokenIdentifier(current.UsernameTokenIdentifier, rp.UsernameTokenIdentifier) {
		d.emit(&wsfeddomain.WsTrustTokenRejected{At: now, TenantID: tenantID, AppliesTo: rst.AppliesTo, Reason: "identifier configuration changed"})
		return c.String(http.StatusUnauthorized, "invalid credentials")
	}
	rp = current

	decision, err := d.wsTrustService().IssueToken(c.Request().Context(), tenantID, d.AttrSchemaRepo, wsfedusecases.TokenRequest{
		RP:                 *rp,
		User:               *user,
		RequestedTokenType: rst.TokenType,
		AuthenticatedAt:    now,
		ClientIP:           clientIP,
	})
	if err != nil {
		return err
	}
	if decision.RejectReason != "" {
		d.emit(&wsfeddomain.WsTrustTokenRejected{At: now, TenantID: tenantID, AppliesTo: rst.AppliesTo, Reason: decision.RejectReason})
		switch decision.RejectKind {
		case wsfedusecases.TokenRejectForbidden:
			return c.String(http.StatusForbidden, decision.RejectReason)
		case wsfedusecases.TokenRejectUnsupported:
			return c.String(http.StatusBadRequest, decision.RejectReason)
		default:
			return c.String(http.StatusInternalServerError, decision.RejectReason)
		}
	}
	result := decision.ClaimResult
	tokenType := decision.TokenType
	signer, err := d.FederationSigner.Resolve(c.Request().Context())
	if err != nil {
		return c.String(http.StatusInternalServerError, "signing credential unavailable")
	}
	signed, _, err := samltoken.BuildSignedAssertion(samltoken.AssertionInput{
		Version:      samlVersion(tokenType),
		Issuer:       cmp.Or(decision.Issuer, support.RequestIssuer(c, d.Issuer)),
		Audience:     rp.EffectiveAudience(),
		Recipient:    rst.AppliesTo,
		IssueInstant: now,
		NotBefore:    now.Add(-1 * time.Minute),
		NotOnOrAfter: now.Add(assertionLifetime),
		AuthnInstant: now,
		AuthnContext: authnContext(wsfeddomain.AuthnPassword),
		NameIDFormat: result.NameIDFormat,
		NameIDValue:  result.NameIDValue,
		Attributes:   assertionAttributes(result.Claims),
	}, signer)
	if err != nil {
		return c.String(http.StatusInternalServerError, "assertion build failed")
	}
	out, err := wstrust.BuildRSTR(signed, rst.MessageID, rst.AppliesTo, string(tokenType), now, now.Add(assertionLifetime))
	if err != nil {
		return c.String(http.StatusInternalServerError, "rstr build failed")
	}
	d.emit(&wsfeddomain.WsTrustTokenIssued{At: now, TenantID: tenantID, AppliesTo: rst.AppliesTo, UserID: user.ID})
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.Blob(http.StatusOK, "application/soap+xml; charset=utf-8", out)
}

func sameUsernameTokenIdentifier(a, b *wsfeddomain.UsernameTokenIdentifier) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (d Deps) recordWsTrustMessageID(c *echo.Context, messageID string, now time.Time) (bool, error) {
	if d.MessageIDReplayStore == nil {
		return true, nil
	}
	return d.MessageIDReplayStore.RecordIfNew(c.Request().Context(), "wstrust:"+messageID, int(assertionLifetime.Seconds()), now)
}
