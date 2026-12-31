package handlers_http

import (
	"cmp"
	"net/http"
	"net/url"
	"time"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"

	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	samltoken "github.com/ambi/idmagic/idmagic/shared/security/tokens_saml"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfed "github.com/ambi/idmagic/idmagic/wsfederation/internal/responses_wsfederation"
	wsfedusecases "github.com/ambi/idmagic/idmagic/wsfederation/internal/usecases"

	"github.com/labstack/echo/v5"
)

// assertionLifetime は発行 assertion / RSTR の有効期間。
const assertionLifetime = 5 * time.Minute

// samlVersion は RP の token type を samltoken の SAML バージョンへ写す。
func samlVersion(t wsfeddomain.WsFedTokenType) samltoken.SAMLVersion {
	if t == wsfeddomain.TokenTypeSAML20 {
		return samltoken.SAML20
	}
	return samltoken.SAML11
}

// authnContext は認証方式クラスを assertion の認証コンテキストへ写す。
func authnContext(m wsfeddomain.AuthnMethodClass) samltoken.AuthnContext {
	switch m {
	case wsfeddomain.AuthnKerberos:
		return samltoken.AuthnContextKerberos
	case wsfeddomain.AuthnPassword:
		return samltoken.AuthnContextPassword
	case wsfeddomain.AuthnMultipleAuthn:
		return samltoken.AuthnContextMultipleAuthn
	default:
		return samltoken.AuthnContextUnspecified
	}
}

// assertionAttributes は発行した claim を assertion の属性へ写す。claim の型を属性の名前にする。
func assertionAttributes(claims []claimdomain.IssuedClaim) []samltoken.Attribute {
	attributes := make([]samltoken.Attribute, 0, len(claims))
	for _, claim := range claims {
		attributes = append(attributes, samltoken.Attribute{Name: claim.ClaimType, Values: claim.Values})
	}
	return attributes
}

// handleWsFed は WS-Federation passive エンドポイントを wa で分岐する。
func (d Deps) handleWsFed(c *echo.Context) error {
	req := wsfeddomain.ParseSignInRequest(c.QueryParam)
	switch req.Wa {
	case wsfeddomain.WaSignIn:
		return d.handleWsFedSignIn(c, req)
	case wsfeddomain.WaSignOut, wsfeddomain.WaSignOutCleanup:
		return d.handleWsFedSignOut(c, req)
	default:
		return c.String(http.StatusBadRequest, "unsupported wa")
	}
}

// handleWsFedSignIn は wire から usecase 入力を組み立て、発行判断の outcome を HTTP に写す。
func (d Deps) handleWsFedSignIn(c *echo.Context, req wsfeddomain.WsFedSignInRequest) error {
	ctx := c.Request().Context()
	authn, _ := d.AuthnResolver.Resolve(ctx, authdomain.HTTPHeadersAdapter{H: c.Request().Header})

	outcome, err := d.signInService().Issue(ctx, wsfedusecases.SignInInput{
		TenantID:           support.RequestTenantID(c),
		EntraApplicationID: c.Param("application_id"),
		Request:            req,
		Authn:              authn,
		ClientIP:           c.RealIP(),
	})
	if err != nil {
		return err
	}
	switch outcome.Kind {
	case wsfedusecases.SignInNeedLogin, wsfedusecases.SignInNeedKerberos:
		if d.NegotiatePassive != nil {
			if handled, err := d.NegotiatePassive(c, c.Request().URL.RequestURI(), wsfeddomain.RequiresKerberos(req.Wauth)); handled || err != nil {
				return err
			}
		}
		if outcome.Kind == wsfedusecases.SignInNeedKerberos {
			d.emit(&wsfeddomain.WsFedSignInRejected{At: clock.Now(), TenantID: support.RequestTenantID(c), Wtrealm: req.Wtrealm, Reason: "requested authentication method was not satisfied: Kerberos authentication unavailable"})
			return c.String(http.StatusBadRequest, "The relying party requires Kerberos authentication, which is unavailable.")
		}
		return c.Redirect(http.StatusSeeOther, loginRedirect(c))
	case wsfedusecases.SignInNeedSecondFactor:
		return d.requireSecondFactor(c, outcome)
	case wsfedusecases.SignInRejected:
		return c.String(http.StatusBadRequest, outcome.Message)
	case wsfedusecases.SignInIssuanceFailed:
		return c.String(http.StatusInternalServerError, outcome.Message)
	case wsfedusecases.SignInForbidden:
		return c.String(http.StatusForbidden, outcome.Message)
	default:
		return d.issuePassiveForm(c, outcome)
	}
}

// requireSecondFactor は、セッションを第二要素の照合の待ちにし、照合の後に同じ要求へ戻す第二要素の
// 画面へ送る。使える第二要素がなければ、待ちにせず拒否する。
func (d Deps) requireSecondFactor(c *echo.Context, o wsfedusecases.SignInOutcome) error {
	if len(d.SecondFactors.SecondFactorMethods(c, o.Authn.UserID)) == 0 {
		const reason = "the requested multi-factor authentication needs a second factor the user does not have"
		d.emit(&wsfeddomain.WsFedSignInRejected{At: o.Now, TenantID: support.RequestTenantID(c), Wtrealm: o.Validated.RelyingParty.Wtrealm, Reason: reason})
		return c.String(http.StatusBadRequest, reason)
	}
	pending, err := d.SecondFactors.RequireSecondFactor(c.Request().Context(), c, o.Authn.SessionID)
	if err != nil {
		return err
	}
	if pending == nil {
		return c.Redirect(http.StatusSeeOther, loginRedirect(c))
	}
	returnTo := c.Request().URL.RequestURI()
	return c.Redirect(http.StatusSeeOther, d.SecondFactors.PendingPath(c, pending)+"?return_to="+url.QueryEscape(returnTo))
}

// issuePassiveForm は発行データから署名済み SAML assertion を RSTR に包み、自動 POST で返す。
func (d Deps) issuePassiveForm(c *echo.Context, o wsfedusecases.SignInOutcome) error {
	tenantID := support.RequestTenantID(c)
	rp := o.Validated.RelyingParty
	signer, err := d.FederationSigner.Resolve(c.Request().Context())
	if err != nil {
		return c.String(http.StatusInternalServerError, "signing credential unavailable")
	}

	signed, _, err := samltoken.BuildSignedAssertion(samltoken.AssertionInput{
		Version:      samlVersion(o.TokenType),
		Issuer:       cmp.Or(o.Issuer, support.RequestIssuer(c, d.Issuer)),
		Audience:     rp.EffectiveAudience(),
		Recipient:    o.Validated.ReplyURL,
		IssueInstant: o.Now,
		NotBefore:    o.Now.Add(-1 * time.Minute),
		NotOnOrAfter: o.Now.Add(assertionLifetime),
		AuthnInstant: time.Unix(o.Authn.AuthTime, 0).UTC(),
		AuthnContext: authnContext(o.AuthnMethod),
		NameIDFormat: o.ClaimResult.NameIDFormat,
		NameIDValue:  o.ClaimResult.NameIDValue,
		Attributes:   assertionAttributes(o.ClaimResult.Claims),
	}, signer)
	if err != nil {
		return c.String(http.StatusInternalServerError, "assertion build failed")
	}

	rstr, err := wsfed.BuildRSTR(signed, rp.Wtrealm, string(o.TokenType), o.Now, o.Now.Add(assertionLifetime))
	if err != nil {
		return c.String(http.StatusInternalServerError, "rstr build failed")
	}
	wresult, err := wsfed.SerializeRSTR(rstr)
	if err != nil {
		return c.String(http.StatusInternalServerError, "rstr serialize failed")
	}
	// 自動 POST は cross-origin の ReplyURL へ form 送信し固定の submit script を含む。
	// 当該レスポンスの CSP に form-action=ReplyURL と script hash を許可する。
	support.SetAutoPostFormCSP(c, o.Validated.ReplyURL)
	formHTML, err := wsfed.RenderPassiveForm(o.Validated.ReplyURL, wresult, o.Validated.Wctx)
	if err != nil {
		return c.String(http.StatusInternalServerError, "form render failed")
	}

	d.emit(&wsfeddomain.WsFedSignInIssued{At: o.Now, TenantID: tenantID, Wtrealm: rp.Wtrealm, UserID: o.Authn.UserID})
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.HTML(http.StatusOK, string(formHTML))
}

// handleWsFedSignOut はローカルセッションを破棄する。wsignout1.0 は許可済み wreply への
// リダイレクトまで行い、wsignoutcleanup1.0 は破棄のみで 200 を返す。
func (d Deps) handleWsFedSignOut(c *echo.Context, req wsfeddomain.WsFedSignInRequest) error {
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)

	if d.SessionManager != nil {
		// 失効できなければ、利用者がやり直せるように Cookie を残す。
		if err := d.SessionManager.Revoke(ctx, c.Request().Header.Get("Cookie")); err != nil {
			return err
		}
	}
	d.clearSessionCookie(c)
	d.emit(&wsfeddomain.WsFedSignOut{At: clock.Now(), TenantID: tenantID, Wtrealm: req.Wtrealm})

	if req.Wa == wsfeddomain.WaSignOut {
		if target := d.signOutService().ResolveReply(ctx, tenantID, c.Param("application_id"), req); target != "" {
			return c.Redirect(http.StatusSeeOther, target)
		}
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.String(http.StatusOK, "signed out")
}

func (d Deps) emit(event spec.DomainEvent) {
	if d.Emit != nil {
		d.Emit(event)
	}
}

func (d Deps) clearSessionCookie(c *echo.Context) {
	c.SetCookie(&http.Cookie{ //nolint:gosec // Secure は HTTPS issuer で有効化、ローカル HTTP 開発では意図的に無効。
		Name: support.TenantCookieName(c, sessiondomain.SessionCookie), Path: support.TenantCookiePath(c),
		Secure: d.SecureCookies() || support.TenantCookieSecure(c), HttpOnly: true, SameSite: http.SameSiteLaxMode,
		MaxAge: -1,
	})
}

// loginRedirect はログイン UI への誘導 URL を、認証後に現在の WS-Fed 要求へ戻す
// return_to つきで組み立てる (同一オリジンの相対パスのみ)。
func loginRedirect(c *echo.Context) string {
	returnTo := c.Request().URL.RequestURI()
	return support.TenantRoute(c, "/login") + "?return_to=" + url.QueryEscape(returnTo)
}
