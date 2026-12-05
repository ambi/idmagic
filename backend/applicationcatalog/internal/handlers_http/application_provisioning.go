// アプリケーションの一括プロビジョニング (wi-69)。Okta / Entra のように、種別を選んで
// プロトコル設定もまとめて入力すると、backend が OAuth2 client / WS-Fed RP を作成し、
// Application と単一 protocol relation を一括で作る。OAuth2/WS-Fed の wire 設定は各 protocol
// context が所有し、本ハンドラは adapter として両者を合成する。
package handlers_http

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	claimports "github.com/ambi/idmagic/backend/claimmapping/ports"

	claimdomain "github.com/ambi/idmagic/backend/claimmapping/domain"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	appusecases "github.com/ambi/idmagic/backend/application/usecases"
	userdomain "github.com/ambi/idmagic/backend/idmanagement/user/domain"
	clientports "github.com/ambi/idmagic/backend/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	samldomain "github.com/ambi/idmagic/backend/saml/domain"
	samlports "github.com/ambi/idmagic/backend/saml/ports"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/spec"
	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/backend/wsfederation/ports"

	"github.com/labstack/echo/v5"
)

const (
	defaultOIDCScope    = "openid profile email"
	defaultServiceScope = "openid"
)

type createApplicationRequest struct {
	Name      string `json:"name"`
	Type      string `json:"type"` // oidc | wsfed | weblink | service
	LaunchURL string `json:"launch_url"`
	// OIDC
	RedirectURIs []string `json:"redirect_uris"`
	// OIDC / service の生成 client 設定。auth 方式は作成時に確定し以後不変。
	Scope                   string          `json:"scope"`
	ClientType              spec.ClientType `json:"client_type"`
	TokenEndpointAuthMethod string          `json:"token_endpoint_auth_method"`
	JwksURI                 string          `json:"jwks_uri"`
	TLSClientAuthSubjectDN  string          `json:"tls_client_auth_subject_dn"`
	// WS-Federation
	Wtrealm      string   `json:"wtrealm"`
	ReplyURLs    []string `json:"reply_urls"`
	NameIDFormat string   `json:"name_id_format"`
	NameIDSource string   `json:"name_id_source"`
	// SAML 2.0
	IDPProfileID                      string   `json:"idp_profile_id"`
	EntityID                          string   `json:"entity_id"`
	ACSURLs                           []string `json:"acs_urls"`
	SLOURL                            string   `json:"slo_url"`
	SignResponse                      bool     `json:"sign_response"`
	WantAuthnRequestsSigned           bool     `json:"want_authn_requests_signed"`
	AuthnRequestSigningCertificatePEM string   `json:"authn_request_signing_certificate_pem"`
}

type wsfedConfig struct {
	Wtrealm      string                         `json:"wtrealm"`
	ReplyURLs    []string                       `json:"reply_urls"`
	Audience     string                         `json:"audience"`
	TokenType    wsfeddomain.WsFedTokenType     `json:"token_type"`
	NameIDFormat string                         `json:"name_id_format"`
	NameIDSource string                         `json:"name_id_source"`
	Rules        []claimdomain.ClaimMappingRule `json:"rules"`
}

type samlConfig struct {
	IDPProfileID                      string                         `json:"idp_profile_id"`
	EntityID                          string                         `json:"entity_id"`
	ACSURLs                           []string                       `json:"acs_urls"`
	SLOURL                            string                         `json:"slo_url"`
	Audience                          string                         `json:"audience"`
	NameIDFormat                      string                         `json:"name_id_format"`
	NameIDSource                      string                         `json:"name_id_source"`
	SignAssertion                     bool                           `json:"sign_assertion"`
	SignResponse                      bool                           `json:"sign_response"`
	WantAuthnRequestsSigned           bool                           `json:"want_authn_requests_signed"`
	AuthnRequestSigningCertificatePEM string                         `json:"authn_request_signing_certificate_pem"`
	Rules                             []claimdomain.ClaimMappingRule `json:"rules"`
}

// nonNilRules は nil スライスを空スライスに正規化する。claim 規則を持たない RP/SP の
// JSON が null ではなく [] になり、UI 側の .length 参照が安全になる。
func nonNilRules(rules []claimdomain.ClaimMappingRule) []claimdomain.ClaimMappingRule {
	if rules == nil {
		return []claimdomain.ClaimMappingRule{}
	}
	return rules
}

// resolveClaimAttributeDefs はこのテナントの属性可視性 floor 判定用に builtin +
// custom 属性定義を解決する。OIDC / WS-Fed / SAML の claim release 上書き検証が共有する。
func (d Deps) resolveClaimAttributeDefs(ctx context.Context, tenantID string) ([]userdomain.UserAttributeDef, error) {
	return claimports.ResolveTenantAttributeDefs(ctx, tenantID, d.AttrSchemaRepo)
}

func (d Deps) handleCreateApplication(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return support.WithIdempotency(c, d.Deps, actor.ID, func(c *echo.Context) error {
		var req createApplicationRequest
		if err := support.DecodeJSON(c.Request(), &req); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
		}
		ctx := c.Request().Context()
		now := time.Now().UTC()

		switch req.Type {
		case "weblink":
			app, err := appusecases.CreateApplication(ctx, d.applicationDeps(), appusecases.CreateApplicationInput{
				ActorUserID: actor.ID, Name: req.Name, Kind: appdomain.ApplicationWeblink,
				LaunchURL: req.LaunchURL, Now: now,
			})
			if err != nil {
				return d.writeApplicationError(c, err)
			}
			return support.NoStoreJSON(c, http.StatusCreated, map[string]any{"application": d.buildApplicationResponse(ctx, support.RequestTenantID(c), app)})

		case "oidc":
			if len(req.RedirectURIs) == 0 {
				return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "Specify at least one redirect URI.")
			}
			registration := clientports.RegisterClientInput{
				ClientName: req.Name, ClientType: req.ClientType, RedirectURIs: req.RedirectURIs,
				GrantTypes:              []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken},
				ResponseTypes:           []spec.ResponseType{spec.ResponseTypeCode},
				TokenEndpointAuthMethod: oauthdomain.TokenEndpointAuthMethod(req.TokenEndpointAuthMethod), Scope: nonEmpty(req.Scope, defaultOIDCScope),
			}
			if dn := strings.TrimSpace(req.TLSClientAuthSubjectDN); dn != "" {
				registration.TlsClientAuthSubjectDN = &dn
			}
			if uri := strings.TrimSpace(req.JwksURI); uri != "" {
				registration.JwksURI = &uri
			}
			result, err := d.Clients.Create(ctx, clientports.CreateAdminOAuth2ClientInput{
				ActorUserID:  actor.ID,
				Registration: registration,
				Now:          now,
			})
			if err != nil {
				return d.writeApplicationError(c, err)
			}
			app, err := d.createCatalogApp(ctx, actor.ID, req, now, appdomain.ApplicationFederated,
				appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: result.Client.ClientID})
			if err != nil {
				return d.writeApplicationError(c, err)
			}
			return support.NoStoreJSON(c, http.StatusCreated, map[string]any{
				"application": d.buildApplicationResponse(ctx, support.RequestTenantID(c), app), "client_id": result.Client.ClientID, "client_secret": result.ClientSecret,
			})

		case "service":
			// M2M / サービスクライアント (client_credentials)。redirect を持たず、ポータルにも
			// 出さない service kind の Application として登録する (Okta の API Services 相当)。
			result, err := d.Clients.Create(ctx, clientports.CreateAdminOAuth2ClientInput{
				ActorUserID: actor.ID,
				Registration: clientports.RegisterClientInput{
					ClientName: req.Name, ClientType: spec.ClientConfidential,
					GrantTypes:              []spec.GrantType{spec.GrantClientCredentials},
					TokenEndpointAuthMethod: "client_secret_basic", Scope: nonEmpty(req.Scope, defaultServiceScope),
				},
				Now: now,
			})
			if err != nil {
				return d.writeApplicationError(c, err)
			}
			app, err := d.createCatalogApp(ctx, actor.ID, req, now, appdomain.ApplicationService,
				appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: result.Client.ClientID})
			if err != nil {
				return d.writeApplicationError(c, err)
			}
			return support.NoStoreJSON(c, http.StatusCreated, map[string]any{
				"application": d.buildApplicationResponse(ctx, support.RequestTenantID(c), app), "client_id": result.Client.ClientID, "client_secret": result.ClientSecret,
			})

		case "wsfed":
			if strings.TrimSpace(req.Wtrealm) == "" || len(req.ReplyURLs) == 0 {
				return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "Specify wtrealm and a reply URL.")
			}
			if d.RelyingParties == nil {
				return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "WS-Federation is unavailable.")
			}
			if err := d.RelyingParties.CreateForApplication(ctx, wsfedports.CreateApplicationRelyingPartyInput{
				TenantID: support.RequestTenantID(c), Wtrealm: req.Wtrealm, DisplayName: req.Name, ReplyURLs: req.ReplyURLs,
				NameIDFormat: req.NameIDFormat, NameIDSource: req.NameIDSource, Now: now,
			}); err != nil {
				if errors.Is(err, wsfedports.ErrRelyingPartyAlreadyRegistered) {
					return writeProtocolAlreadyRegistered(c)
				}
				return err
			}
			app, err := d.createCatalogApp(ctx, actor.ID, req, now, appdomain.ApplicationFederated,
				appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolWsFed, Wtrealm: req.Wtrealm})
			if err != nil {
				return d.writeApplicationError(c, err)
			}
			return support.NoStoreJSON(c, http.StatusCreated, map[string]any{"application": d.buildApplicationResponse(ctx, support.RequestTenantID(c), app)})

		case "saml":
			if strings.TrimSpace(req.EntityID) == "" || len(req.ACSURLs) == 0 {
				return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "Specify an entity ID and an ACS URL.")
			}
			return d.createSAMLApplication(c, actor.ID, req.LaunchURL, samlports.CreateApplicationServiceProviderInput{
				TenantID: support.RequestTenantID(c), EntityID: req.EntityID, DisplayName: req.Name,
				IDPProfileID: req.IDPProfileID, ACSURLs: req.ACSURLs, SLOURL: req.SLOURL,
				NameIDFormat: req.NameIDFormat, NameIDSource: req.NameIDSource,
				SignResponse: req.SignResponse, WantAuthnRequestsSigned: req.WantAuthnRequestsSigned,
				AuthnRequestSigningCertificatePEM: req.AuthnRequestSigningCertificatePEM, Now: now,
			})

		default:
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The type must be oidc, wsfed, saml, or weblink.")
		}
	})
}

// createSAMLApplication は、Saml に SP を作らせてから、その SP と関連付けた federated の Application を作り、
// 汎用の作成と同じ 201 の応答を書く。SP の名前は sp.DisplayName をアプリケーションの名前にも使う。
func (d Deps) createSAMLApplication(c *echo.Context, actorUserID, launchURL string, sp samlports.CreateApplicationServiceProviderInput) error {
	if d.ServiceProviders == nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "SAML is unavailable.")
	}
	ctx := c.Request().Context()
	if err := d.ServiceProviders.CreateForApplication(ctx, sp); err != nil {
		return writeServiceProviderError(c, err)
	}
	app, err := d.createCatalogApp(ctx, actorUserID, createApplicationRequest{Name: sp.DisplayName, LaunchURL: launchURL}, sp.Now, appdomain.ApplicationFederated,
		appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolSAML, EntityID: sp.EntityID})
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	return support.NoStoreJSON(c, http.StatusCreated, map[string]any{"application": d.buildApplicationResponse(ctx, sp.TenantID, app)})
}

// createCatalogApp は指定 kind の Application と不変な単一 protocol relation を作成する。
func (d Deps) createCatalogApp(ctx context.Context, actorUserID string, req createApplicationRequest, now time.Time, kind appdomain.ApplicationKind, protocol appdomain.ApplicationProtocol) (*appdomain.Application, error) {
	app, err := appusecases.CreateApplication(ctx, d.applicationDeps(), appusecases.CreateApplicationInput{
		ActorUserID: actorUserID, Name: req.Name, Kind: kind, LaunchURL: req.LaunchURL,
		Protocol: &protocol, Now: now,
	})
	if err != nil {
		return nil, err
	}
	// 通常 protocol CRUD は ownership を変更しない。Application 作成経路だけが
	// memory adapter の domain projection に application_id を同期する。
	switch protocol.Type {
	case appdomain.ApplicationProtocolOIDC:
		if err := d.Clients.BindApplication(ctx, app.TenantID, protocol.ClientID, app.ID); err != nil {
			return nil, err
		}
	case appdomain.ApplicationProtocolSAML:
		if err := d.ServiceProviders.BindApplication(ctx, app.TenantID, protocol.EntityID, app.ID); err != nil {
			return nil, err
		}
	case appdomain.ApplicationProtocolWsFed:
		if err := d.RelyingParties.BindApplication(ctx, app.TenantID, protocol.Wtrealm, app.ID); err != nil {
			return nil, err
		}
	}
	return app, nil
}

// resolveProtocolConfig は Application の relation から OAuth2 client / WS-Fed RP の
// 実設定を解決して返す (アプリ詳細表示用)。
func (d Deps) resolveProtocolConfig(c *echo.Context, app *appdomain.Application) (*oidcConfig, *wsfedConfig, *samlConfig) {
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	var oidc *oidcConfig
	var wsfed *wsfedConfig
	var saml *samlConfig
	if app.Protocol != nil {
		protocol := app.Protocol
		switch protocol.Type {
		case appdomain.ApplicationProtocolOIDC:
			if config, err := d.oidcConfiguration(ctx, tenantID, protocol.ClientID, time.Now().UTC()); err == nil {
				oidc = config
			}
		case appdomain.ApplicationProtocolWsFed:
			if d.RelyingParties == nil {
				break
			}
			find := d.RelyingParties.Find
			key := protocol.Wtrealm
			if isMicrosoft365(app) {
				find, key = d.RelyingParties.FindEntra, app.ID
			}
			if rp, err := find(ctx, tenantID, key); err == nil && rp != nil {
				wsfed = &wsfedConfig{
					Wtrealm: rp.Wtrealm, ReplyURLs: rp.ReplyURLs,
					Audience: rp.Audience, TokenType: rp.EffectiveTokenType(),
					NameIDFormat: rp.ClaimPolicy.NameID.Format, NameIDSource: rp.ClaimPolicy.NameID.SourceAttribute,
					Rules: nonNilRules(rp.ClaimPolicy.Rules),
				}
			}
		case appdomain.ApplicationProtocolSAML:
			if d.ServiceProviders == nil {
				break
			}
			if sp, err := d.ServiceProviders.Find(ctx, tenantID, protocol.EntityID); err == nil && sp != nil {
				saml = &samlConfig{
					IDPProfileID: sp.EffectiveIDPProfileID(),
					EntityID:     sp.EntityID, ACSURLs: sp.ACSURLs, SLOURL: sp.SLOURL,
					Audience: sp.Audience, NameIDFormat: sp.ClaimPolicy.NameID.Format,
					NameIDSource:  sp.ClaimPolicy.NameID.SourceAttribute,
					SignAssertion: sp.SignAssertion, SignResponse: sp.SignResponse,
					WantAuthnRequestsSigned:           sp.WantAuthnRequestsSigned,
					AuthnRequestSigningCertificatePEM: sp.AuthnRequestSigningCertificatePEM,
					Rules:                             nonNilRules(sp.ClaimPolicy.Rules),
				}
			}
		}
	}
	return oidc, wsfed, saml
}

type updateOIDCRequest struct {
	RedirectURIs       *[]string                       `json:"redirect_uris"`
	GrantTypes         *[]spec.GrantType               `json:"grant_types"`
	ResponseTypes      *[]spec.ResponseType            `json:"response_types"`
	Scope              *string                         `json:"scope"`
	RequirePAR         *bool                           `json:"require_pushed_authorization_requests"`
	DpopBoundTokens    *bool                           `json:"dpop_bound_access_tokens"`
	SubSourceAttribute *string                         `json:"sub_source_attribute"`
	Rules              *[]claimdomain.ClaimMappingRule `json:"rules"`
}

// specifiedFields は、要求で指定した項目の JSON の名前を返す。
func (r updateOIDCRequest) specifiedFields() []string {
	return specified(
		field{r.RedirectURIs != nil, "redirect_uris"},
		field{r.GrantTypes != nil, "grant_types"},
		field{r.ResponseTypes != nil, "response_types"},
		field{r.Scope != nil, "scope"},
		field{r.RequirePAR != nil, "require_pushed_authorization_requests"},
		field{r.DpopBoundTokens != nil, "dpop_bound_access_tokens"},
		field{r.SubSourceAttribute != nil, "sub_source_attribute"},
		field{r.Rules != nil, "rules"},
	)
}

// field は、更新の要求の一つの項目について、指定の有無と JSON の名前を組にする。
type field struct {
	set  bool
	name string
}

func specified(fields ...field) []string {
	var names []string
	for _, f := range fields {
		if f.set {
			names = append(names, f.name)
		}
	}
	return names
}

func (d Deps) handleUpdateOIDCConfig(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	app, err := d.requireApp(c)
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	clientID := bindingKeyOf(app, appdomain.ApplicationProtocolOIDC)
	if clientID == "" {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The OIDC binding does not exist.")
	}
	var req updateOIDCRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	if req.Rules != nil {
		defs, err := d.resolveClaimAttributeDefs(ctx, tenantID)
		if err != nil {
			return err
		}
		if err := claimdomain.ValidateClaimReleaseRules(*req.Rules, defs); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
		}
	}
	if _, err := d.Clients.Update(ctx, clientports.UpdateAdminOAuth2ClientInput{
		ActorUserID: actor.ID, ClientID: clientID,
		RedirectURIs: req.RedirectURIs, GrantTypes: req.GrantTypes, ResponseTypes: req.ResponseTypes,
		Scope: req.Scope, RequirePAR: req.RequirePAR, DpopBoundTokens: req.DpopBoundTokens,
		Now: time.Now().UTC(),
	}); err != nil {
		return d.writeApplicationError(c, err)
	}
	if req.SubSourceAttribute != nil || req.Rules != nil {
		now := time.Now().UTC()
		if err := d.Clients.UpdateClaims(ctx, tenantID, clientID, clientports.ClientClaimUpdate{
			SubSourceAttribute: req.SubSourceAttribute, Rules: req.Rules, Now: now,
		}); err != nil {
			if errors.Is(err, clientports.ErrCatalogClientNotFound) {
				return support.WriteProblem(c, http.StatusNotFound, "not_found", "The client does not exist.")
			}
			return err
		}
		d.Emit(&appdomain.ApplicationClaimMappingUpdated{
			At: now, TenantID: tenantID, ActorUserID: actor.ID, ApplicationID: app.ID, Protocol: string(appdomain.ApplicationProtocolOIDC),
		})
	}
	d.emitProtocolConfigUpdated(tenantID, actor.ID, app.ID, req.specifiedFields(), time.Now().UTC())
	return c.NoContent(http.StatusNoContent)
}

// emitProtocolConfigUpdated は、成功したプロトコル設定の更新を、要求で指定した項目の
// JSON の名前とともに ApplicationUpdated として記録する。値を比べないのは、変更の有無を
// 所有者の保存が決め、カタログには返らないためである。項目を一つも指定しない更新は記録しない。
func (d Deps) emitProtocolConfigUpdated(tenantID, actorUserID, applicationID string, fields []string, now time.Time) {
	if len(fields) == 0 {
		return
	}
	d.Emit(&appdomain.ApplicationUpdated{
		At: now, TenantID: tenantID, ActorUserID: actorUserID, ApplicationID: applicationID, ChangedFields: fields,
	})
}

type updateWsFedRequest struct {
	ReplyURLs    *[]string                       `json:"reply_urls"`
	Audience     *string                         `json:"audience"`
	TokenType    *wsfeddomain.WsFedTokenType     `json:"token_type"`
	NameIDFormat *string                         `json:"name_id_format"`
	NameIDSource *string                         `json:"name_id_source"`
	Rules        *[]claimdomain.ClaimMappingRule `json:"rules"`
}

// specifiedFields は、要求で指定した項目の JSON の名前を返す。
func (r updateWsFedRequest) specifiedFields() []string {
	return specified(
		field{r.ReplyURLs != nil, "reply_urls"},
		field{r.Audience != nil, "audience"},
		field{r.TokenType != nil, "token_type"},
		field{r.NameIDFormat != nil, "name_id_format"},
		field{r.NameIDSource != nil, "name_id_source"},
		field{r.Rules != nil, "rules"},
	)
}

func (d Deps) handleUpdateWsFedConfig(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	app, err := d.requireApp(c)
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	wtrealm := bindingKeyOf(app, appdomain.ApplicationProtocolWsFed)
	if wtrealm == "" || d.RelyingParties == nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The WS-Federation binding does not exist.")
	}
	if isMicrosoft365(app) {
		return d.writeApplicationError(c, errEntraApplicationProtected)
	}
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	rp, err := d.RelyingParties.Find(ctx, tenantID, wtrealm)
	if err != nil || rp == nil {
		return writeRelyingPartyNotFound(c)
	}
	var req updateWsFedRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	if req.Rules != nil {
		defs, err := d.resolveClaimAttributeDefs(ctx, tenantID)
		if err != nil {
			return err
		}
		if err := claimdomain.ValidateClaimReleaseRules(*req.Rules, defs); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
		}
	}
	now := time.Now().UTC()
	if err := d.RelyingParties.Update(ctx, wsfedports.UpdateRelyingPartyInput{
		TenantID: tenantID, Wtrealm: wtrealm,
		ReplyURLs: req.ReplyURLs, Audience: req.Audience, TokenType: req.TokenType,
		NameIDFormat: req.NameIDFormat, NameIDSource: req.NameIDSource, Rules: req.Rules, Now: now,
	}); err != nil {
		switch {
		case errors.Is(err, wsfedports.ErrInvalidTokenType):
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The token_type is invalid.")
		case errors.Is(err, wsfedports.ErrRelyingPartyNotFound):
			return writeRelyingPartyNotFound(c)
		}
		return err
	}
	if req.NameIDSource != nil || req.Rules != nil {
		d.Emit(&appdomain.ApplicationClaimMappingUpdated{
			At: now, TenantID: tenantID, ActorUserID: actor.ID, ApplicationID: app.ID, Protocol: string(appdomain.ApplicationProtocolWsFed),
		})
	}
	d.emitProtocolConfigUpdated(tenantID, actor.ID, app.ID, req.specifiedFields(), now)
	return c.NoContent(http.StatusNoContent)
}

type updateSamlRequest struct {
	IDPProfileID                      *string                         `json:"idp_profile_id"`
	ACSURLs                           *[]string                       `json:"acs_urls"`
	SLOURL                            *string                         `json:"slo_url"`
	Audience                          *string                         `json:"audience"`
	NameIDFormat                      *string                         `json:"name_id_format"`
	NameIDSource                      *string                         `json:"name_id_source"`
	SignAssertion                     *bool                           `json:"sign_assertion"`
	SignResponse                      *bool                           `json:"sign_response"`
	WantAuthnRequestsSigned           *bool                           `json:"want_authn_requests_signed"`
	AuthnRequestSigningCertificatePEM *string                         `json:"authn_request_signing_certificate_pem"`
	Rules                             *[]claimdomain.ClaimMappingRule `json:"rules"`
}

// specifiedFields は、要求で指定した項目の JSON の名前を返す。
func (r updateSamlRequest) specifiedFields() []string {
	return specified(
		field{r.IDPProfileID != nil, "idp_profile_id"},
		field{r.ACSURLs != nil, "acs_urls"},
		field{r.SLOURL != nil, "slo_url"},
		field{r.Audience != nil, "audience"},
		field{r.NameIDFormat != nil, "name_id_format"},
		field{r.NameIDSource != nil, "name_id_source"},
		field{r.SignAssertion != nil, "sign_assertion"},
		field{r.SignResponse != nil, "sign_response"},
		field{r.WantAuthnRequestsSigned != nil, "want_authn_requests_signed"},
		field{r.AuthnRequestSigningCertificatePEM != nil, "authn_request_signing_certificate_pem"},
		field{r.Rules != nil, "rules"},
	)
}

func (d Deps) handleUpdateSamlConfig(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	app, err := d.requireApp(c)
	if err != nil {
		return d.writeApplicationError(c, err)
	}
	entityID := bindingKeyOf(app, appdomain.ApplicationProtocolSAML)
	if entityID == "" || d.ServiceProviders == nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The SAML binding does not exist.")
	}
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	sp, err := d.ServiceProviders.Find(ctx, tenantID, entityID)
	if err != nil || sp == nil {
		return writeServiceProviderNotFound(c)
	}
	var req updateSamlRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	if req.Rules != nil {
		defs, err := d.resolveClaimAttributeDefs(ctx, tenantID)
		if err != nil {
			return err
		}
		if err := claimdomain.ValidateClaimReleaseRules(*req.Rules, defs); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
		}
	}
	now := time.Now().UTC()
	if err := d.ServiceProviders.Update(ctx, samlports.UpdateServiceProviderInput{
		TenantID: tenantID, EntityID: entityID,
		IDPProfileID: req.IDPProfileID, ACSURLs: req.ACSURLs, SLOURL: req.SLOURL, Audience: req.Audience,
		NameIDFormat: req.NameIDFormat, NameIDSource: req.NameIDSource,
		SignAssertion: req.SignAssertion, SignResponse: req.SignResponse,
		WantAuthnRequestsSigned:           req.WantAuthnRequestsSigned,
		AuthnRequestSigningCertificatePEM: req.AuthnRequestSigningCertificatePEM,
		Rules:                             req.Rules, Now: now,
	}); err != nil {
		if errors.Is(err, samlports.ErrServiceProviderNotFound) {
			return writeServiceProviderNotFound(c)
		}
		return writeServiceProviderError(c, err)
	}
	if req.NameIDSource != nil || req.Rules != nil {
		d.Emit(&appdomain.ApplicationClaimMappingUpdated{
			At: now, TenantID: tenantID, ActorUserID: actor.ID, ApplicationID: app.ID, Protocol: string(appdomain.ApplicationProtocolSAML),
		})
	}
	d.emitProtocolConfigUpdated(tenantID, actor.ID, app.ID, req.specifiedFields(), now)
	return c.NoContent(http.StatusNoContent)
}

func writeRelyingPartyNotFound(c *echo.Context) error {
	return support.WriteProblem(c, http.StatusNotFound, "not_found", "The relying party does not exist.")
}

func writeServiceProviderNotFound(c *echo.Context) error {
	return support.WriteProblem(c, http.StatusNotFound, "not_found", "The service provider does not exist.")
}

// writeProtocolAlreadyRegistered は、作成しようとした wtrealm または entityID の RP と SP が
// すでにあることを 409 に写す。Entra の RP か、どの Application に属するかを区別しない。
func writeProtocolAlreadyRegistered(c *echo.Context) error {
	return support.WriteProblem(c, http.StatusConflict, "protocol_already_registered", "A relying party or service provider with this identifier already exists.")
}

// writeServiceProviderError は、Saml が拒否した SP の設定を 400 または 409 に写す。それ以外は大域のエラー写像へ渡す。
// 長さの上限のエラーは大域のエラー写像が 422 にする。
func writeServiceProviderError(c *echo.Context, err error) error {
	switch {
	case errors.Is(err, samlports.ErrServiceProviderAlreadyRegistered):
		return writeProtocolAlreadyRegistered(c)
	case errors.Is(err, samlports.ErrSigningCertificateRequired):
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "Specify a certificate for AuthnRequest signature verification.")
	case errors.Is(err, samldomain.ErrInvalidIDPProfile), errors.Is(err, samldomain.ErrDedicatedIDPProfileCardinality):
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	return err
}

func (d Deps) requireApp(c *echo.Context) (*appdomain.Application, error) {
	app, err := d.ApplicationRepo.FindByID(c.Request().Context(), support.RequestTenantID(c), c.Param("id"))
	if err != nil {
		return nil, err
	}
	if app == nil {
		return nil, appusecases.ErrApplicationNotFound
	}
	return app, nil
}

func bindingKeyOf(app *appdomain.Application, bindingType appdomain.ApplicationProtocolType) string {
	if app.Protocol == nil || app.Protocol.Type != bindingType {
		return ""
	}
	switch bindingType {
	case appdomain.ApplicationProtocolWsFed:
		return app.Protocol.Wtrealm
	case appdomain.ApplicationProtocolSAML:
		return app.Protocol.EntityID
	default:
		return app.Protocol.ClientID
	}
}

func nonEmpty(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}
