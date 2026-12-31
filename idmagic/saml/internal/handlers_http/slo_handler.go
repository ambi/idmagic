package handlers_http

import (
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	sessiondomain "github.com/ambi/idmagic/idmagic/authentication/session/domain"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	samlusecases "github.com/ambi/idmagic/idmagic/saml/internal/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/beevik/etree"
	"github.com/labstack/echo/v5"
)

// handleSamlSLO は SAML Single Logout を処理する。ローカルセッションを破棄し、要求元 SP の
// SingleLogoutService が登録されていれば許可済みの返送先へリダイレクトする。判定不能・未登録の
// 返送先へはリダイレクトしない (open redirect 防止)。
func (d Deps) handleSamlSLO(c *echo.Context) error {
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	if samlRequest := samlParam(c, "SAMLRequest", ""); samlRequest != "" {
		return d.handleSamlLogoutRequest(c, samlRequest, samlParam(c, "RelayState", ""))
	}
	entityID := samlParam(c, "entityID", "sp")
	relayState := samlParam(c, "RelayState", "")

	if d.SessionManager != nil {
		// 失効できなければ、利用者がやり直せるように Cookie を残す。
		if err := d.SessionManager.Revoke(ctx, c.Request().Header.Get("Cookie")); err != nil {
			return err
		}
	}
	d.clearSessionCookie(c)
	d.emit(&samldomain.SamlLogout{At: clock.Now(), TenantID: tenantID, EntityID: entityID})

	if target := d.logoutService().ResolveRedirect(ctx, tenantID, requestedIDPProfileID(c), entityID, relayState); target != "" {
		return c.Redirect(http.StatusSeeOther, target)
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.String(http.StatusOK, "signed out")
}

func (d Deps) handleSamlLogoutRequest(c *echo.Context, encodedRequest, relayState string) error {
	now := clock.Now()
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	binding := samldomain.BindingRedirect
	var (
		xml []byte
		err error
	)
	if c.Request().Method == http.MethodPost {
		binding = samldomain.BindingPOST
		xml, err = samldomain.DecodePost(encodedRequest)
	} else {
		xml, err = samldomain.DecodeRedirect(encodedRequest)
	}
	if err != nil {
		return c.String(http.StatusBadRequest, "invalid LogoutRequest")
	}
	req, err := samldomain.ParseLogoutRequest(xml)
	if err != nil {
		return c.String(http.StatusBadRequest, "invalid LogoutRequest")
	}
	if d.SamlSPRepo == nil {
		return c.String(http.StatusBadRequest, "SAML is not available")
	}
	profile, err := d.requireIDPProfile(c)
	if err != nil {
		return err
	}
	expectedDestination := d.idpProfileURL(c, profile.ProfileID, "slo")
	decision, err := d.logoutService().ValidateLogoutRequest(ctx, samlusecases.LogoutRequestInput{
		TenantID:            tenantID,
		ProfileID:           profile.ProfileID,
		Request:             req,
		Binding:             binding,
		RawXML:              xml,
		RawQuery:            c.Request().URL.RawQuery,
		ExpectedDestination: expectedDestination,
	})
	if err != nil {
		return err
	}
	if decision.EmitLogout {
		d.emit(&samldomain.SamlLogout{At: now, TenantID: tenantID, EntityID: req.Issuer})
	}
	if decision.BadRequest != "" {
		return c.String(http.StatusBadRequest, decision.BadRequest)
	}
	sp := decision.SP

	if d.SessionManager != nil {
		// 失効できなければ、利用者がやり直せるように Cookie を残す。
		if err := d.SessionManager.Revoke(ctx, c.Request().Header.Get("Cookie")); err != nil {
			return err
		}
	}
	d.clearSessionCookie(c)
	d.emit(&samldomain.SamlLogout{At: now, TenantID: tenantID, EntityID: req.Issuer})
	target, err := d.logoutResponseRedirect(c, *sp, req.ID, relayState, now)
	if err != nil {
		return err
	}
	return c.Redirect(http.StatusSeeOther, target)
}

// logoutResponseRedirect は、LogoutResponse を SP の SLO の URL へ HTTP-Redirect binding で返す URL を作る。
// Bindings 3.4.4.1 に従い、XML には署名を置かず、クエリの SigAlg と Signature で署名する。
func (d Deps) logoutResponseRedirect(c *echo.Context, sp samldomain.SamlServiceProvider, inResponseTo, relayState string, now time.Time) (string, error) {
	if d.FederationSigner == nil {
		return "", fmt.Errorf("SAML signer is required")
	}
	signer, err := d.FederationSigner.Resolve(idpProfileSigningContext(c, requestedIDPProfileID(c)))
	if err != nil {
		return "", err
	}
	response, err := d.buildLogoutResponse(c, sp, inResponseTo, now)
	if err != nil {
		return "", err
	}
	encoded, err := samldomain.EncodeRedirect(response)
	if err != nil {
		return "", err
	}
	query := "SAMLResponse=" + url.QueryEscape(encoded)
	if relayState != "" {
		query += "&RelayState=" + url.QueryEscape(relayState)
	}
	signed, err := signer.SignRedirectQuery(query)
	if err != nil {
		return "", err
	}
	return sp.SLOURL + "?" + signed, nil
}

// buildLogoutResponse は、署名を持たない LogoutResponse の XML を組み立てる。
func (d Deps) buildLogoutResponse(c *echo.Context, sp samldomain.SamlServiceProvider, inResponseTo string, now time.Time) ([]byte, error) {
	profileID := requestedIDPProfileID(c)
	doc := etree.NewDocument()
	resp := doc.CreateElement("samlp:LogoutResponse")
	resp.CreateAttr("xmlns:samlp", "urn:oasis:names:tc:SAML:2.0:protocol")
	resp.CreateAttr("xmlns:saml", "urn:oasis:names:tc:SAML:2.0:assertion")
	resp.CreateAttr("ID", fmt.Sprintf("_logout-%d", now.UnixNano()))
	resp.CreateAttr("Version", "2.0")
	resp.CreateAttr("IssueInstant", now.Format(time.RFC3339))
	resp.CreateAttr("Destination", sp.SLOURL)
	resp.CreateAttr("InResponseTo", inResponseTo)
	resp.CreateElement("saml:Issuer").SetText(d.idpProfileEntityID(c, profileID))
	status := resp.CreateElement("samlp:Status")
	status.CreateElement("samlp:StatusCode").CreateAttr("Value", "urn:oasis:names:tc:SAML:2.0:status:Success")
	var b strings.Builder
	if _, err := doc.WriteTo(&b); err != nil {
		return nil, err
	}
	return []byte(b.String()), nil
}

func (d Deps) clearSessionCookie(c *echo.Context) {
	c.SetCookie(&http.Cookie{ //nolint:gosec // Secure は HTTPS issuer で有効化、ローカル HTTP 開発では意図的に無効。
		Name: support.TenantCookieName(c, sessiondomain.SessionCookie), Path: support.TenantCookiePath(c),
		Secure: d.SecureCookies() || support.TenantCookieSecure(c), HttpOnly: true, SameSite: http.SameSiteLaxMode,
		MaxAge: -1,
	})
}

// samlParam は、POST なら本文だけ、それ以外ならクエリだけから primary を取り、空なら fallback を引く。
// 両方を読むと、手前の機器や署名の検証が見る値と、処理する値が食い違う (REQ-SAML-009)。
func samlParam(c *echo.Context, primary, fallback string) string {
	read := c.QueryParam
	if c.Request().Method == http.MethodPost {
		read = c.Request().PostFormValue
	}
	if v := read(primary); v != "" || fallback == "" {
		return v
	}
	return read(fallback)
}
