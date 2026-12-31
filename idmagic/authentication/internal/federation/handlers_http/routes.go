package handlers_http

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"path"
	"strings"
	"time"
	"uuid"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	httpdeps "github.com/ambi/idmagic/idmagic/authentication/internal/deps_http"
	federationdomain "github.com/ambi/idmagic/idmagic/authentication/internal/federation/domain"
	oidcprotocol "github.com/ambi/idmagic/idmagic/authentication/internal/federation/protocol_oidc"
	samlprotocol "github.com/ambi/idmagic/idmagic/authentication/internal/federation/protocol_saml"
	federationusecases "github.com/ambi/idmagic/idmagic/authentication/internal/federation/usecases"
	sessionusecases "github.com/ambi/idmagic/idmagic/authentication/internal/session/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"

	"github.com/labstack/echo/v5"
)

type Deps struct {
	Broker federationusecases.BrokerDeps
	Auth   httpdeps.Deps
	OIDC   *oidcprotocol.Client
}

func RegisterRoutes(group *echo.Group, deps Deps) {
	group.GET("/api/auth/federation/providers", deps.listPublicProviders)
	group.GET("/api/auth/federation/start", deps.start)
	group.GET("/api/auth/federation/oidc/callback", func(c *echo.Context) error {
		return deps.complete(c, c.QueryParam("state"), c.QueryParam("code"), "/api/auth/federation/oidc/callback")
	})
	group.POST("/api/auth/federation/saml/callback", func(c *echo.Context) error {
		return deps.complete(c, c.Request().PostFormValue("RelayState"), c.Request().PostFormValue("SAMLResponse"), "/api/auth/federation/saml/callback")
	})
	group.GET("/api/account/v1/linked-identities", deps.listLinked)
	group.POST("/api/account/v1/linked-identities/:provider_id", deps.startLinking)
	group.DELETE("/api/account/v1/linked-identities/:provider_id", deps.unlink)
	group.GET("/api/admin/v1/identity-providers", deps.listAdmin)
	group.POST("/api/admin/v1/identity-providers", deps.createAdmin)
	group.PUT("/api/admin/v1/identity-providers/:provider_id", deps.updateAdmin)
	group.DELETE("/api/admin/v1/identity-providers/:provider_id", deps.deleteAdmin)
	group.POST("/api/admin/v1/identity-providers/:provider_id/activate", deps.activate)
	group.POST("/api/admin/v1/identity-providers/:provider_id/disable", deps.disable)
	group.POST("/api/admin/v1/identity-providers/metadata-preview", deps.previewMetadata)
	group.POST("/api/admin/v1/identity-providers/:provider_id/test", deps.test)
	group.POST("/api/admin/v1/identity-providers/:provider_id/mapping-preview", deps.previewMapping)
}

type providerSummary struct {
	ID          string                    `json:"id"`
	DisplayName string                    `json:"display_name"`
	Protocol    federationdomain.Protocol `json:"protocol"`
}

type connectionInput struct {
	DisplayName             string                                   `json:"display_name"`
	Protocol                federationdomain.Protocol                `json:"protocol"`
	Issuer                  string                                   `json:"issuer"`
	ClientID                string                                   `json:"client_id"`
	SecretReference         string                                   `json:"secret_reference"`
	AuthorizationEndpoint   string                                   `json:"authorization_endpoint"`
	TokenEndpoint           string                                   `json:"token_endpoint"`
	TokenEndpointAuthMethod federationdomain.TokenEndpointAuthMethod `json:"token_endpoint_auth_method"`
	JWKSURI                 string                                   `json:"jwks_uri"`
	SAMLSSOURL              string                                   `json:"saml_sso_url"`
	SAMLEntityID            string                                   `json:"saml_entity_id"`
	SAMLSigningCertificates []string                                 `json:"saml_signing_certificates"`
	ClaimMapping            federationdomain.ClaimMapping            `json:"claim_mapping"`
	LinkingPolicy           federationdomain.LinkingPolicy           `json:"linking_policy"`
	JITProvisioning         bool                                     `json:"jit_provisioning"`
	AllowedEmailDomains     []string                                 `json:"allowed_email_domains"`
}

// apply は入力を接続へ写し、SAML の署名の証明書を保存する正規の PEM に揃える。
// 返すエラーは、解析できない証明書を示し、呼び出し元は 400 と invalid_request にする。
func (input connectionInput) apply(connection *federationdomain.IdentityProviderConnection) error {
	connection.DisplayName = input.DisplayName
	connection.Protocol = input.Protocol
	connection.Issuer = input.Issuer
	connection.ClientID = input.ClientID
	connection.SecretReference = input.SecretReference
	connection.AuthorizationEndpoint = input.AuthorizationEndpoint
	connection.TokenEndpoint = input.TokenEndpoint
	connection.JWKSURI = input.JWKSURI
	connection.SAMLSSOURL = input.SAMLSSOURL
	connection.SAMLEntityID = input.SAMLEntityID
	connection.SAMLSigningCertificates = input.SAMLSigningCertificates
	connection.ClaimMapping = input.ClaimMapping
	connection.LinkingPolicy = input.LinkingPolicy
	connection.JITProvisioning = input.JITProvisioning
	connection.AllowedEmailDomains = input.AllowedEmailDomains
	if connection.Protocol != federationdomain.ProtocolSAML {
		// 省略は Discovery §3 のデフォルトの client_secret_basic として保存する (REQ-AUTHENTICATION-025)。
		connection.TokenEndpointAuthMethod = input.TokenEndpointAuthMethod.Effective()
		return nil
	}
	certificates, err := federationdomain.NormalizeSAMLSigningCertificates(input.SAMLSigningCertificates)
	if err != nil {
		return err
	}
	connection.SAMLSigningCertificates = certificates
	return nil
}

func (d Deps) listPublicProviders(c *echo.Context) error {
	connections, err := d.Broker.Connections.List(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return err
	}
	providers := make([]providerSummary, 0, len(connections))
	for _, connection := range connections {
		if connection.Active() {
			providers = append(providers, providerSummary{
				ID: connection.ID, DisplayName: connection.DisplayName, Protocol: connection.Protocol,
			})
		}
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"providers": providers})
}

// start は外部 IdP でのログインを始める（StartFederatedLogin）。
func (d Deps) start(c *echo.Context) error {
	returnTo := c.QueryParam("return_to")
	if returnTo != "" && !validReturnTo(c, returnTo) {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "return_to is invalid.")
	}
	return d.redirectToProvider(c, c.QueryParam("provider_id"), returnTo, "")
}

// startLinking は、ステップアップ認証を済ませた本人の User へ外部 IdP の ID を連携し始める（LinkExternalIdentity）。
func (d Deps) startLinking(c *echo.Context) error {
	r := contract.LinkExternalIdentity{}
	providerID := c.Param("provider_id")
	if providerID == "" {
		providerID = c.QueryParam("provider_id")
	}
	returnTo := c.QueryParam("return_to")
	if returnTo != "" && !validReturnTo(c, returnTo) {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "return_to is invalid.")
	}
	if err := d.Auth.VerifyBrowserRequest(c); err != nil {
		return err
	}
	sub, _, err := httpdeps.RequireStepUpSession(d.Auth, c)
	if err != nil {
		return httpdeps.RefuseWithoutStepUp(c, err, r)
	}
	return d.redirectToProvider(c, providerID, returnTo, sub)
}

// redirectToProvider は IdP への要求を作り、利用者を IdP へ送る。linkUserID が空でなければ、
// 戻ったときにその User へ外部の ID を連携する。
func (d Deps) redirectToProvider(c *echo.Context, providerID, returnTo, linkUserID string) error {
	connection, err := d.Broker.Connections.Find(c.Request().Context(), support.RequestTenantID(c), providerID)
	if err != nil || connection == nil || !connection.Active() {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The identity provider is unavailable.")
	}
	callbackPath := "/api/auth/federation/oidc/callback"
	if connection.Protocol == federationdomain.ProtocolSAML {
		callbackPath = "/api/auth/federation/saml/callback"
	}
	callbackURL := support.TenantURL(c, callbackPath, d.Auth.Issuer)
	start, err := federationusecases.StartLogin(
		c.Request().Context(), d.Broker, providerID, returnTo, linkUserID, callbackURL, clock.Now(),
	)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "federation_failed", "The identity provider login could not be started.")
	}
	return c.Redirect(http.StatusSeeOther, start.RedirectTo)
}

func (d Deps) complete(c *echo.Context, state, response, callbackPath string) error {
	if state == "" || response == "" {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The federation response is incomplete.")
	}
	broker := d.Broker
	// 組み立て地点は Broker.Sessions と同じ SessionManager を Auth へ渡す。Auth が持たない構成
	// (セッションだけの結合) では、リスクを算出しない Broker.Sessions.Create に任せる。
	if d.Auth.SessionManager != nil {
		broker.CreatePrimarySession = func(_ context.Context, userID string, amr []string, now time.Time) (*authdomain.AuthenticationContext, error) {
			return d.Auth.CreatePrimarySession(c, userID, amr, now, 0, 0) //nolint:contextcheck // The Echo request carries the same context and the device cookie.
		}
	}
	completion, err := federationusecases.CompleteLogin(
		c.Request().Context(), broker, state, response,
		support.TenantURL(c, callbackPath, d.Auth.Issuer), clock.Now(),
	)
	if err != nil {
		return support.WriteProblem(c, http.StatusUnauthorized, "federation_failed", "The identity provider response was rejected.")
	}
	c.SetCookie(&http.Cookie{ //nolint:gosec // Secure is enabled for HTTPS issuers; local HTTP development intentionally disables it.
		Name:  support.TenantCookieName(c, sessionusecases.SessionCookie),
		Value: completion.Authentication.SessionID, Path: support.TenantCookiePath(c),
		Secure:   d.Auth.SecureCookies() || support.TenantCookieSecure(c),
		HttpOnly: true, SameSite: http.SameSiteLaxMode, MaxAge: sessionusecases.SessionTTLSeconds,
	})
	if completion.LinkingMethod == federationusecases.LinkingMethodExplicit {
		return c.Redirect(http.StatusSeeOther, support.TenantRoute(c, "/account/security"))
	}
	if completion.ReturnTo != "" {
		return c.Redirect(http.StatusSeeOther, completion.ReturnTo)
	}
	if completion.User != nil && completion.Authentication != nil {
		// The OAuth2 resume endpoint applies the existing transaction's application policy,
		// consent, and required-action gates after the Authentication-owned callback.
		return c.Redirect(http.StatusSeeOther, support.TenantRoute(c, "/authorize/resume"))
	}
	return errors.New("federation completion is incomplete")
}

func (d Deps) listLinked(c *echo.Context) error {
	authn, err := httpdeps.RequireAuthenticatedAuthn(d.Auth, c)
	if err != nil {
		return contract.RefuseAccount(c, err, contract.ListLinkedExternalIdentities{})
	}
	identities, err := d.Broker.Identities.ListByUser(
		c.Request().Context(), support.RequestTenantID(c), authn.UserID,
	)
	if err != nil {
		return err
	}
	for _, identity := range identities {
		identity.ExternalSubject = ""
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"identities": toFederatedIdentityResponses(identities)})
}

func (d Deps) unlink(c *echo.Context) error {
	if err := d.Auth.VerifyBrowserRequest(c); err != nil {
		return err
	}
	r := contract.UnlinkExternalIdentity{}
	if _, _, err := httpdeps.RequireStepUpSession(d.Auth, c); err != nil {
		return httpdeps.RefuseWithoutStepUp(c, err, r)
	}
	authn, err := httpdeps.RequireAuthenticatedAuthn(d.Auth, c)
	if err != nil {
		return contract.RefuseAccount(c, err, r)
	}
	if err := federationusecases.UnlinkIdentity(
		c.Request().Context(), d.Broker, authn, c.Param("provider_id"), clock.Now(),
	); err != nil {
		return support.WriteProblem(c, http.StatusForbidden, "unlink_denied", "The linked identity cannot be removed.")
	}
	return c.NoContent(http.StatusNoContent)
}

// requireBrowserAdmin は状態を変える管理操作の前提であり、Origin と CSRF を検証してから
// requireAdmin と同じ判定をする。
func (d Deps) requireBrowserAdmin(c *echo.Context) error {
	if err := d.Auth.VerifyBrowserRequest(c); err != nil {
		return err
	}
	return d.requireAdmin(c)
}

func (d Deps) requireAdmin(c *echo.Context) error {
	if _, err := d.Auth.RequireAdmin(c); err != nil {
		return d.Auth.WriteAdminAccessError(c, err)
	}
	return nil
}

func (d Deps) listAdmin(c *echo.Context) error {
	if err := d.requireAdmin(c); err != nil {
		return err
	}
	connections, err := d.Broker.Connections.List(c.Request().Context(), support.RequestTenantID(c))
	if err != nil {
		return err
	}
	for _, connection := range connections {
		withSecretPresence(connection)
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"connections": toConnectionResponses(connections)})
}

// withSecretPresence sets ClientSecretConfigured from whatever secret value the connection
// currently carries (decrypted plaintext, a legacy env: reference, or none) and then clears
// SecretReference so the caller can pass the connection straight into a JSON response without
// resolved secret material lingering in memory beyond this point. SecretReference is already
// excluded from JSON output (`json:"-"`); the explicit clear here is defense in depth.
func withSecretPresence(connection *federationdomain.IdentityProviderConnection) *federationdomain.IdentityProviderConnection {
	connection.ClientSecretConfigured = connection.SecretReference != ""
	connection.SecretReference = ""
	return connection
}

func (d Deps) createAdmin(c *echo.Context) error {
	if err := d.Auth.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.Auth.RequireAdmin(c)
	if err != nil {
		return d.Auth.WriteAdminAccessError(c, err)
	}
	return support.WithIdempotency(c, d.Auth.Deps, actor.ID, func(c *echo.Context) error {
		var input connectionInput
		if err := support.DecodeJSON(c.Request(), &input); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
		}
		var connection federationdomain.IdentityProviderConnection
		if err := input.apply(&connection); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
		}
		now := clock.Now()
		if connection.ID == "" {
			connection.ID = uuid.NewV4().String()
		}
		connection.TenantID, connection.Status = support.RequestTenantID(c), federationdomain.ConnectionDisabled
		connection.CreatedAt, connection.UpdatedAt = now, now
		if err := connection.Validate(); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
		}
		if err := d.Broker.Connections.Create(c.Request().Context(), &connection); err != nil {
			return err
		}
		return support.NoStoreJSON(c, http.StatusCreated, toConnectionResponse(withSecretPresence(&connection)))
	})
}

func (d Deps) updateAdmin(c *echo.Context) error {
	if err := d.requireBrowserAdmin(c); err != nil {
		return err
	}
	existing, err := d.Broker.Connections.Find(c.Request().Context(), support.RequestTenantID(c), c.Param("provider_id"))
	if err != nil || existing == nil {
		return support.WriteProblem(c, http.StatusNotFound, "not_found", "The identity provider does not exist.")
	}
	var input connectionInput
	if err := support.DecodeJSON(c.Request(), &input); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	var connection federationdomain.IdentityProviderConnection
	if err := input.apply(&connection); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	secret := connection.SecretReference
	connection.SecretReference = ""
	var invalid error
	saved, err := d.Broker.Connections.Update(c.Request().Context(), existing.TenantID, existing.ID, secret, func(current *federationdomain.IdentityProviderConnection) error {
		updated := connection
		updated.ID, updated.TenantID, updated.CreatedAt = current.ID, current.TenantID, current.CreatedAt
		updated.ClientSecretConfigured = current.ClientSecretConfigured
		updated.Status = federationusecases.ResolveUpdatedStatus(*current, updated)
		updated.UpdatedAt = clock.Now()
		invalid = updated.Validate()
		if invalid != nil {
			return invalid
		}
		*current = updated
		return nil
	})
	if invalid != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", invalid.Error())
	}
	if err != nil {
		return err
	}
	if saved == nil {
		return support.WriteProblem(c, http.StatusNotFound, "not_found", "The identity provider does not exist.")
	}
	return support.NoStoreJSON(c, http.StatusOK, toConnectionResponse(saved))
}

func (d Deps) deleteAdmin(c *echo.Context) error {
	if err := d.requireBrowserAdmin(c); err != nil {
		return err
	}
	err := federationusecases.DeleteConnection(c.Request().Context(), d.Broker, support.RequestTenantID(c), c.Param("provider_id"))
	if errors.Is(err, federationusecases.ErrConnectionInUse) {
		return support.WriteProblem(c, http.StatusConflict, "connection_in_use", "The identity provider still has linked identities.")
	}
	if err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

func (d Deps) activate(c *echo.Context) error {
	return d.changeStatus(c, true)
}

func (d Deps) disable(c *echo.Context) error {
	return d.changeStatus(c, false)
}

func (d Deps) changeStatus(c *echo.Context, activate bool) error {
	if err := d.requireBrowserAdmin(c); err != nil {
		return err
	}
	now := clock.Now()
	var refused error
	saved, err := d.Broker.Connections.Update(c.Request().Context(), support.RequestTenantID(c), c.Param("provider_id"), "", func(connection *federationdomain.IdentityProviderConnection) error {
		if activate {
			refused = connection.Activate(now)
		} else {
			connection.Disable(now)
		}
		return refused
	})
	if refused != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_state", refused.Error())
	}
	if err != nil {
		return err
	}
	if saved == nil {
		return support.WriteProblem(c, http.StatusNotFound, "not_found", "The identity provider does not exist.")
	}
	return c.NoContent(http.StatusNoContent)
}

func (d Deps) previewMetadata(c *echo.Context) error {
	if err := d.requireBrowserAdmin(c); err != nil {
		return err
	}
	var input struct {
		Issuer string `json:"issuer"`
	}
	if err := support.DecodeJSON(c.Request(), &input); err != nil || strings.TrimSpace(input.Issuer) == "" {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "A JSON request with an issuer is required.")
	}
	if d.OIDC == nil {
		return support.WriteProblem(c, http.StatusBadRequest, "metadata_invalid", "The identity provider metadata could not be retrieved.")
	}
	metadata, err := d.OIDC.Discover(c.Request().Context(), input.Issuer)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "metadata_invalid", "The identity provider metadata was rejected.")
	}
	return support.NoStoreJSON(c, http.StatusOK, toMetadataPreviewResponse(metadata))
}

type connectionTestResult struct {
	Success  bool     `json:"success"`
	Failures []string `json:"failures"`
}

func (d Deps) test(c *echo.Context) error {
	if err := d.requireBrowserAdmin(c); err != nil {
		return err
	}
	connection, err := d.Broker.Connections.Find(c.Request().Context(), support.RequestTenantID(c), c.Param("provider_id"))
	if err != nil || connection == nil {
		return support.WriteProblem(c, http.StatusNotFound, "not_found", "The identity provider does not exist.")
	}
	var failures []string
	if err := connection.Validate(); err != nil {
		failures = append(failures, err.Error())
	} else {
		switch connection.Protocol {
		case federationdomain.ProtocolOIDC:
			if d.OIDC == nil {
				failures = append(failures, "OIDC connection testing is unavailable")
			} else {
				failures = d.OIDC.TestConnection(c.Request().Context(), *connection)
			}
		case federationdomain.ProtocolSAML:
			failures = samlprotocol.ValidateSigningCertificates(connection.SAMLSigningCertificates, clock.Now())
		}
	}
	if failures == nil {
		failures = []string{}
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{
		"result": connectionTestResult{Success: len(failures) == 0, Failures: failures},
	})
}

func (d Deps) previewMapping(c *echo.Context) error {
	if err := d.requireBrowserAdmin(c); err != nil {
		return err
	}
	connection, err := d.Broker.Connections.Find(
		c.Request().Context(), support.RequestTenantID(c), c.Param("provider_id"),
	)
	if err != nil || connection == nil {
		return support.WriteProblem(c, http.StatusNotFound, "not_found", "The identity provider does not exist.")
	}
	var input struct {
		Claims map[string]any `json:"claims"`
	}
	if err := support.DecodeJSON(c.Request(), &input); err != nil || input.Claims == nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "A claims object is required.")
	}
	preview, err := oidcprotocol.NormalizeClaims(connection.ClaimMapping, input.Claims)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_mapping", err.Error())
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"preview": toNormalizedClaimsResponse(preview)})
}

func validReturnTo(c *echo.Context, raw string) bool {
	if strings.Contains(raw, "\\") {
		return false
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.IsAbs() || parsed.Host != "" || parsed.Fragment != "" || path.Clean(parsed.Path) != parsed.Path {
		return false
	}
	for _, root := range []string{support.TenantRoute(c, "/admin"), support.TenantRoute(c, "/account")} {
		if parsed.Path == root || strings.HasPrefix(parsed.Path, root+"/") {
			return true
		}
	}
	return false
}
