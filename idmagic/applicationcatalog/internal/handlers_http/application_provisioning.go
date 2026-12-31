// アプリケーションの一括プロビジョニング。Okta / Entra のように、種別を選んで
// プロトコル設定もまとめて入力すると、backend が OAuth2 client / WS-Fed RP を作成し、
// Application と単一 protocol relation を一括で作る。OAuth2/WS-Fed の wire 設定は各 protocol
// context が所有し、本ハンドラは adapter として両者を合成する。
package handlers_http

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	claimports "github.com/ambi/idmagic/idmagic/claimmapping/ports"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appusecases "github.com/ambi/idmagic/idmagic/application/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	samlports "github.com/ambi/idmagic/idmagic/saml/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"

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
	RedirectURIs             []string `json:"redirect_uris"`
	ClientIDMetadataDocument *string  `json:"client_id_metadata_document"`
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
	fields                            map[string]json.RawMessage
}

func (r *createApplicationRequest) UnmarshalJSON(raw []byte) error {
	type request createApplicationRequest
	if err := json.Unmarshal(raw, (*request)(r)); err != nil {
		return err
	}
	if r.ClientIDMetadataDocument == nil {
		return nil
	}
	return json.Unmarshal(raw, &r.fields)
}

type wsfedConfig struct {
	Wtrealm                 string                               `json:"wtrealm"`
	ReplyURLs               []string                             `json:"reply_urls"`
	Audience                string                               `json:"audience"`
	TokenType               wsfeddomain.WsFedTokenType           `json:"token_type"`
	NameIDFormat            string                               `json:"name_id_format"`
	NameIDSource            string                               `json:"name_id_source"`
	Rules                   []claimMappingRuleResponse           `json:"rules"`
	UsernameTokenIdentifier *wsfeddomain.UsernameTokenIdentifier `json:"username_token_identifier,omitempty"`
}

type samlConfig struct {
	IDPProfileID                      string                     `json:"idp_profile_id"`
	EntityID                          string                     `json:"entity_id"`
	ACSURLs                           []string                   `json:"acs_urls"`
	SLOURL                            string                     `json:"slo_url"`
	Audience                          string                     `json:"audience"`
	NameIDFormat                      string                     `json:"name_id_format"`
	NameIDSource                      string                     `json:"name_id_source"`
	SignAssertion                     bool                       `json:"sign_assertion"`
	SignResponse                      bool                       `json:"sign_response"`
	WantAuthnRequestsSigned           bool                       `json:"want_authn_requests_signed"`
	AuthnRequestSigningCertificatePEM string                     `json:"authn_request_signing_certificate_pem"`
	Rules                             []claimMappingRuleResponse `json:"rules"`
}

// resolveClaimAttributeDefs はこのテナントの属性可視性 floor 判定用に builtin +
// custom 属性定義を解決する。OIDC / WS-Fed / SAML の claim release 上書き検証が共有する。
func (d Deps) resolveClaimAttributeDefs(ctx context.Context, tenantID string) ([]userdomain.UserAttributeDef, error) {
	return claimports.ResolveTenantAttributeDefs(ctx, tenantID, d.AttrSchemaRepo)
}

// createdApplication は作成の応答である。クライアントを生成した種類だけが client_id と、一度だけの
// client_secret を持つ。シークレットのない public client でも、生成した種類では空の値を返す。
type createdApplication struct {
	Application  applicationResponse `json:"application"`
	ClientID     *string             `json:"client_id,omitempty"`
	ClientSecret *string             `json:"client_secret,omitempty"`
}

func (d Deps) handleCreateApplication(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	r := contract.CreateAdminApplication{}
	return support.WithIdempotency(c, d.Deps, actor.ID, func(c *echo.Context) error {
		var req createApplicationRequest
		if err := support.DecodeJSON(c.Request(), &req); err != nil {
			return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
		}
		ctx := c.Request().Context()
		now := clock.Now()
		if req.ClientIDMetadataDocument != nil {
			return d.createMetadataDocumentApplication(c, r, actor.ID, req, now)
		}

		switch req.Type {
		case "weblink":
			app, err := appusecases.CreateApplication(ctx, d.applicationDeps(), appusecases.CreateApplicationInput{
				ActorUserID: actor.ID, Name: req.Name, Kind: appdomain.ApplicationWeblink,
				LaunchURL: req.LaunchURL, Now: now,
			})
			if invalid, ok := invalidApplicationRequest(err); ok {
				return r.Status400(c, invalid)
			}
			if err != nil {
				return err
			}
			return r.Status201(c, contract.JSON(createdApplication{Application: d.buildApplicationResponse(ctx, support.RequestTenantID(c), app)}))

		case "oidc":
			if len(req.RedirectURIs) == 0 {
				return r.Status400(c, contract.Problem("invalid_request", "Specify at least one redirect URI."))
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
			if invalid, ok := invalidClientMetadata(err); ok {
				return r.Status400(c, invalid)
			}
			if err != nil {
				return err
			}
			app, err := d.createCatalogApp(ctx, actor.ID, req, now, appdomain.ApplicationFederated,
				appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: result.Client.ClientID})
			if invalid, ok := invalidApplicationRequest(err); ok {
				return r.Status400(c, invalid)
			}
			if err != nil {
				return err
			}
			return r.Status201(c, contract.JSON(createdApplication{
				Application: d.buildApplicationResponse(ctx, support.RequestTenantID(c), app), ClientID: &result.Client.ClientID, ClientSecret: &result.ClientSecret,
			}))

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
			if invalid, ok := invalidClientMetadata(err); ok {
				return r.Status400(c, invalid)
			}
			if err != nil {
				return err
			}
			app, err := d.createCatalogApp(ctx, actor.ID, req, now, appdomain.ApplicationService,
				appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: result.Client.ClientID})
			if invalid, ok := invalidApplicationRequest(err); ok {
				return r.Status400(c, invalid)
			}
			if err != nil {
				return err
			}
			return r.Status201(c, contract.JSON(createdApplication{
				Application: d.buildApplicationResponse(ctx, support.RequestTenantID(c), app), ClientID: &result.Client.ClientID, ClientSecret: &result.ClientSecret,
			}))

		case "wsfed":
			if strings.TrimSpace(req.Wtrealm) == "" || len(req.ReplyURLs) == 0 {
				return r.Status400(c, contract.Problem("invalid_request", "Specify wtrealm and a reply URL."))
			}
			if d.RelyingParties == nil {
				return r.Status400(c, contract.Problem("invalid_request", "WS-Federation is unavailable."))
			}
			if err := d.RelyingParties.CreateForApplication(ctx, wsfedports.CreateApplicationRelyingPartyInput{
				TenantID: support.RequestTenantID(c), Wtrealm: req.Wtrealm, DisplayName: req.Name, ReplyURLs: req.ReplyURLs,
				NameIDFormat: req.NameIDFormat, NameIDSource: req.NameIDSource, Now: now,
			}); err != nil {
				if errors.Is(err, wsfedports.ErrRelyingPartyAlreadyRegistered) {
					return r.Status409(c, problemProtocolAlreadyRegistered)
				}
				return err
			}
			app, err := d.createCatalogApp(ctx, actor.ID, req, now, appdomain.ApplicationFederated,
				appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolWsFed, Wtrealm: req.Wtrealm})
			if invalid, ok := invalidApplicationRequest(err); ok {
				return r.Status400(c, invalid)
			}
			if err != nil {
				return err
			}
			return r.Status201(c, contract.JSON(createdApplication{Application: d.buildApplicationResponse(ctx, support.RequestTenantID(c), app)}))

		case "saml":
			if strings.TrimSpace(req.EntityID) == "" || len(req.ACSURLs) == 0 {
				return r.Status400(c, contract.Problem("invalid_request", "Specify an entity ID and an ACS URL."))
			}
			return d.createSAMLApplication(c, r, actor.ID, req.LaunchURL, samlports.CreateApplicationServiceProviderInput{
				TenantID: support.RequestTenantID(c), EntityID: req.EntityID, DisplayName: req.Name,
				IDPProfileID: req.IDPProfileID, ACSURLs: req.ACSURLs, SLOURL: req.SLOURL,
				NameIDFormat: req.NameIDFormat, NameIDSource: req.NameIDSource,
				SignResponse: req.SignResponse, WantAuthnRequestsSigned: req.WantAuthnRequestsSigned,
				AuthnRequestSigningCertificatePEM: req.AuthnRequestSigningCertificatePEM, Now: now,
			})

		default:
			return r.Status400(c, contract.Problem("invalid_request", "The type must be oidc, wsfed, saml, or weblink."))
		}
	})
}

func (d Deps) createMetadataDocumentApplication(c *echo.Context, r contract.CreateAdminApplication, actorID string, req createApplicationRequest, now time.Time) error {
	if req.Type != "oidc" {
		return r.Status400(c, contract.Problem("invalid_request", "Specify an OIDC client ID metadata document URL."))
	}
	for name, value := range req.fields {
		if string(value) == "null" {
			continue
		}
		switch strings.ToLower(name) {
		case "redirect_uris", "client_type", "token_endpoint_auth_method", "jwks_uri", "tls_client_auth_subject_dn":
			return r.Status400(c, contract.Problem("invalid_request", "client_id_metadata_document is only accepted for OIDC and cannot be combined with other client metadata fields."))
		}
	}
	ctx := c.Request().Context()
	result, err := d.Clients.Create(ctx, clientports.CreateAdminOAuth2ClientInput{
		ActorUserID: actorID, ClientIDMetadataDocument: req.ClientIDMetadataDocument,
		Registration: clientports.RegisterClientInput{Scope: nonEmpty(req.Scope, defaultOIDCScope)}, Now: now,
	})
	if invalid, ok := invalidClientMetadata(err); ok {
		return r.Status400(c, invalid)
	}
	if errors.Is(err, clientports.ErrClientAlreadyRegistered) {
		return r.Status409(c, contract.Problem("protocol_already_registered", "A client with this identifier already exists."))
	}
	if err != nil {
		return err
	}
	client := result.Client
	app, err := d.createCatalogApp(ctx, actorID, req, now, appdomain.ApplicationFederated,
		appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: client.ClientID})
	if err != nil {
		cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if app != nil {
			return errors.Join(err, appusecases.DeleteApplication(cleanupCtx, d.applicationDeps(), actorID, app.ID, now))
		}
		if cleanupErr := d.Clients.DeleteForApplication(cleanupCtx, client.TenantID, client.ClientID); cleanupErr != nil {
			return errors.Join(err, cleanupErr)
		}
		if d.QuotaRepo != nil {
			if cleanupErr := d.QuotaRepo.Decrement(cleanupCtx, client.TenantID, tenancydomain.ResourceOAuth2Clients, 1); cleanupErr != nil {
				return errors.Join(err, cleanupErr)
			}
		}
		if invalid, ok := invalidApplicationRequest(err); ok {
			return r.Status400(c, invalid)
		}
		return err
	}
	return r.Status201(c, contract.JSON(createdApplication{
		Application: d.buildApplicationResponse(ctx, client.TenantID, app), ClientID: &client.ClientID,
	}))
}

// createSAMLApplication は、Saml に SP を作らせてから、その SP と関連付けた federated の Application を作り、
// 汎用の作成と同じ 201 の応答を書く。SP の名前は sp.DisplayName をアプリケーションの名前にも使う。
// r は呼び出し元の操作の型であり、Application の入力検証の失敗をその操作の 400 で書く。
func (d Deps) createSAMLApplication(c *echo.Context, r applicationCreation, actorUserID, launchURL string, sp samlports.CreateApplicationServiceProviderInput) error {
	if d.ServiceProviders == nil {
		return r.Status400(c, contract.Problem("invalid_request", "SAML is unavailable."))
	}
	ctx := c.Request().Context()
	err := d.ServiceProviders.CreateForApplication(ctx, sp)
	if body, ok := serviceProviderRegistered(err); ok {
		return r.Status409(c, body)
	}
	if body, ok := invalidServiceProvider(err); ok {
		return r.Status400(c, body)
	}
	if err != nil {
		return err
	}
	app, err := d.createCatalogApp(ctx, actorUserID, createApplicationRequest{Name: sp.DisplayName, LaunchURL: launchURL}, sp.Now, appdomain.ApplicationFederated,
		appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolSAML, EntityID: sp.EntityID})
	if invalid, ok := invalidApplicationRequest(err); ok {
		return r.Status400(c, invalid)
	}
	if err != nil {
		return err
	}
	return r.Status201(c, contract.JSON(map[string]any{"application": d.buildApplicationResponse(ctx, sp.TenantID, app)}))
}

// applicationCreation は、Application を作成する操作（作成と、テンプレートからの作成）の型が満たす。
type applicationCreation interface {
	Status201(c *echo.Context, body contract.Body) error
	Status400(c *echo.Context, body contract.Body) error
	Status409(c *echo.Context, body contract.Body) error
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
			if config, err := d.oidcConfiguration(ctx, tenantID, protocol.ClientID, clock.Now()); err == nil {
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
					Rules:                   nonNilRules(rp.ClaimPolicy.Rules),
					UsernameTokenIdentifier: rp.UsernameTokenIdentifier,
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
	McpEntitlementResourceIDs *[]string                       `json:"mcp_entitlement_resource_ids"`
	RedirectURIs              *[]string                       `json:"redirect_uris"`
	GrantTypes                *[]spec.GrantType               `json:"grant_types"`
	ResponseTypes             *[]spec.ResponseType            `json:"response_types"`
	Scope                     *string                         `json:"scope"`
	RequirePAR                *bool                           `json:"require_pushed_authorization_requests"`
	DpopBoundTokens           *bool                           `json:"dpop_bound_access_tokens"`
	SubSourceAttribute        *string                         `json:"sub_source_attribute"`
	Rules                     *[]claimdomain.ClaimMappingRule `json:"rules"`
	fields                    map[string]json.RawMessage
}

func (r *updateOIDCRequest) UnmarshalJSON(raw []byte) error {
	type request updateOIDCRequest
	if err := json.Unmarshal(raw, (*request)(r)); err != nil {
		return err
	}
	return json.Unmarshal(raw, &r.fields)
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
		field{r.McpEntitlementResourceIDs != nil, "mcp_entitlement_resource_ids"},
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
	r := contract.UpdateApplicationOidcConfig{}
	app, err := d.requireApp(c)
	switch {
	case applicationMissing(err):
		return r.Status404(c, problemApplicationNotFound)
	case err != nil:
		return err
	}
	if bindingKeyOf(app, appdomain.ApplicationProtocolOIDC) == "" {
		return r.Status400(c, contract.Problem("invalid_request", "The OIDC binding does not exist."))
	}
	var req updateOIDCRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	ctx := c.Request().Context()
	if err := d.checkOIDCClaimRules(ctx, support.RequestTenantID(c), req); err != nil {
		if refusal, ok := errors.AsType[*claimRulesRefusal](err); ok {
			return r.Status400(c, contract.Problem("invalid_request", refusal.Error()))
		}
		return err
	}
	if err := d.applyOIDCConfig(ctx, actor.ID, app, req, nil); err != nil {
		if errors.Is(err, errCIMDScopeOnly) {
			return r.Status400(c, contract.Problem("invalid_request", cimdScopeOnlyDetail))
		}
		if invalid, ok := invalidClientMetadata(err); ok {
			return r.Status400(c, invalid)
		}
		if errors.Is(err, clientports.ErrCatalogClientNotFound) {
			return r.Status404(c, contract.Problem("not_found", "The client does not exist."))
		}
		return err
	}
	return r.Status204(c, contract.NoContent())
}

// claimRulesRefusal は、クレームの規則を要求の内容を理由に拒否したことを表す。属性定義の読み取りの失敗とは区別する。
type claimRulesRefusal struct{ error }

// checkOIDCClaimRules は、テナントの属性定義に照らしてクレームの規則を検査する。
func (d Deps) checkOIDCClaimRules(ctx context.Context, tenantID string, req updateOIDCRequest) error {
	if req.Rules == nil {
		return nil
	}
	if err := oauthdomain.ValidateEntitlementClaimRules(*req.Rules); err != nil {
		return &claimRulesRefusal{err}
	}
	defs, err := d.resolveClaimAttributeDefs(ctx, tenantID)
	if err != nil {
		return err
	}
	if err := claimdomain.ValidateClaimReleaseRules(*req.Rules, defs); err != nil {
		return &claimRulesRefusal{err}
	}
	return nil
}

// applyOIDCConfig は、app のクライアントの設定とクレームを保存し、変更のイベントを発行する。
// checkCurrent は、固定したクライアントの変更前の値に対して呼ぶ。
func (d Deps) applyOIDCConfig(
	ctx context.Context, actorUserID string, app *appdomain.Application, req updateOIDCRequest,
	checkCurrent func(*oauthdomain.OAuth2Client) error,
) error {
	clientID := bindingKeyOf(app, appdomain.ApplicationProtocolOIDC)
	if _, err := d.Clients.Update(ctx, clientports.UpdateAdminOAuth2ClientInput{
		ActorUserID: actorUserID, ClientID: clientID,
		CheckCurrent: func(client *oauthdomain.OAuth2Client) error {
			if checkCurrent != nil {
				if err := checkCurrent(client); err != nil {
					return err
				}
			}
			if client.MetadataDocument {
				for name, value := range req.fields {
					if !strings.EqualFold(name, "scope") && string(value) != "null" {
						return errCIMDScopeOnly
					}
				}
			}
			return nil
		},
		RedirectURIs: req.RedirectURIs, GrantTypes: req.GrantTypes, ResponseTypes: req.ResponseTypes,
		Scope: req.Scope, RequirePAR: req.RequirePAR, DpopBoundTokens: req.DpopBoundTokens,
		McpEntitlementResourceIDs: req.McpEntitlementResourceIDs,
		Now:                       clock.Now(),
	}); err != nil {
		return err
	}
	if req.SubSourceAttribute != nil || req.Rules != nil {
		now := clock.Now()
		if err := d.Clients.UpdateClaims(ctx, app.TenantID, clientID, clientports.ClientClaimUpdate{
			SubSourceAttribute: req.SubSourceAttribute, Rules: req.Rules, Now: now,
		}); err != nil {
			return err
		}
		d.Emit(&appdomain.ApplicationClaimMappingUpdated{
			At: now, TenantID: app.TenantID, ActorUserID: actorUserID, ApplicationID: app.ID, Protocol: string(appdomain.ApplicationProtocolOIDC),
		})
	}
	d.emitProtocolConfigUpdated(app.TenantID, actorUserID, app.ID, req.specifiedFields(), clock.Now())
	return nil
}

const cimdScopeOnlyDetail = "Only scope can be updated for a client ID metadata document."

var errCIMDScopeOnly = errors.New("only scope can be updated for a client ID metadata document")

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
	ReplyURLs               *[]string                       `json:"reply_urls"`
	Audience                *string                         `json:"audience"`
	TokenType               *wsfeddomain.WsFedTokenType     `json:"token_type"`
	NameIDFormat            *string                         `json:"name_id_format"`
	NameIDSource            *string                         `json:"name_id_source"`
	Rules                   *[]claimdomain.ClaimMappingRule `json:"rules"`
	UsernameTokenIdentifier json.RawMessage                 `json:"username_token_identifier"`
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
		field{r.UsernameTokenIdentifier != nil, "username_token_identifier"},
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
	r := contract.UpdateApplicationWsFedConfig{}
	app, err := d.requireApp(c)
	switch {
	case applicationMissing(err):
		return r.Status404(c, problemApplicationNotFound)
	case err != nil:
		return err
	}
	wtrealm := bindingKeyOf(app, appdomain.ApplicationProtocolWsFed)
	if wtrealm == "" || d.RelyingParties == nil {
		return r.Status400(c, contract.Problem("invalid_request", "The WS-Federation binding does not exist."))
	}
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	var req updateWsFedRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	var identifier *wsfeddomain.UsernameTokenIdentifier
	if req.UsernameTokenIdentifier != nil {
		if err := json.Unmarshal(req.UsernameTokenIdentifier, &identifier); err != nil {
			return r.Status400(c, contract.Problem("invalid_request", "The UsernameToken identifier is invalid."))
		}
	}
	var entraApplicationID string
	if isMicrosoft365(app) {
		if req.UsernameTokenIdentifier == nil || len(req.specifiedFields()) != 1 {
			return r.Status409(c, problemEntraRelyingParty)
		}
		entraApplicationID = app.ID
	} else {
		rp, err := d.RelyingParties.Find(ctx, tenantID, wtrealm)
		if err != nil || rp == nil {
			return r.Status404(c, problemRelyingPartyNotFound)
		}
	}
	if req.Rules != nil {
		defs, err := d.resolveClaimAttributeDefs(ctx, tenantID)
		if err != nil {
			return err
		}
		if err := claimdomain.ValidateClaimReleaseRules(*req.Rules, defs); err != nil {
			return r.Status400(c, contract.Problem("invalid_request", err.Error()))
		}
	}
	now := clock.Now()
	if err := d.RelyingParties.Update(ctx, wsfedports.UpdateRelyingPartyInput{
		TenantID: tenantID, Wtrealm: wtrealm,
		ReplyURLs: req.ReplyURLs, Audience: req.Audience, TokenType: req.TokenType,
		NameIDFormat: req.NameIDFormat, NameIDSource: req.NameIDSource, Rules: req.Rules, Now: now,
		IdentifierSpecified: req.UsernameTokenIdentifier != nil, UsernameTokenIdentifier: identifier, EntraApplicationID: entraApplicationID,
	}); err != nil {
		switch {
		case errors.Is(err, wsfedports.ErrInvalidTokenType):
			return r.Status400(c, contract.Problem("invalid_request", "The token_type is invalid."))
		case errors.Is(err, wsfedports.ErrInvalidUsernameTokenIdentifier):
			return r.Status400(c, contract.Problem("invalid_request", "The UsernameToken identifier or directory connector is invalid."))
		case errors.Is(err, wsfedports.ErrRelyingPartyNotFound):
			return r.Status404(c, problemRelyingPartyNotFound)
		}
		return err
	}
	if req.NameIDSource != nil || req.Rules != nil {
		d.Emit(&appdomain.ApplicationClaimMappingUpdated{
			At: now, TenantID: tenantID, ActorUserID: actor.ID, ApplicationID: app.ID, Protocol: string(appdomain.ApplicationProtocolWsFed),
		})
	}
	d.emitProtocolConfigUpdated(tenantID, actor.ID, app.ID, req.specifiedFields(), now)
	return r.Status204(c, contract.NoContent())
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
	r := contract.UpdateApplicationSamlConfig{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	app, err := d.requireApp(c)
	switch {
	case applicationMissing(err):
		return contract.UpdateApplicationSamlConfig{}.Status404(c, problemApplicationNotFound)
	case err != nil:
		return err
	}
	entityID := bindingKeyOf(app, appdomain.ApplicationProtocolSAML)
	if entityID == "" || d.ServiceProviders == nil {
		return r.Status400(c, contract.Problem("invalid_request", "The SAML binding does not exist."))
	}
	ctx := c.Request().Context()
	tenantID := support.RequestTenantID(c)
	sp, err := d.ServiceProviders.Find(ctx, tenantID, entityID)
	if err != nil || sp == nil {
		return r.Status404(c, problemServiceProviderNotFound)
	}
	var req updateSamlRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	if req.Rules != nil {
		defs, err := d.resolveClaimAttributeDefs(ctx, tenantID)
		if err != nil {
			return err
		}
		if err := claimdomain.ValidateClaimReleaseRules(*req.Rules, defs); err != nil {
			return r.Status400(c, contract.Problem("invalid_request", err.Error()))
		}
	}
	now := clock.Now()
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
			return r.Status404(c, problemServiceProviderNotFound)
		}
		if body, ok := invalidServiceProvider(err); ok {
			return r.Status400(c, body)
		}
		return err
	}
	if req.NameIDSource != nil || req.Rules != nil {
		d.Emit(&appdomain.ApplicationClaimMappingUpdated{
			At: now, TenantID: tenantID, ActorUserID: actor.ID, ApplicationID: app.ID, Protocol: string(appdomain.ApplicationProtocolSAML),
		})
	}
	d.emitProtocolConfigUpdated(tenantID, actor.ID, app.ID, req.specifiedFields(), now)
	return r.Status204(c, contract.NoContent())
}

var (
	problemRelyingPartyNotFound    = contract.Problem("not_found", "The relying party does not exist.")
	problemServiceProviderNotFound = contract.Problem("not_found", "The service provider does not exist.")
	// problemProtocolAlreadyRegistered は、作成しようとした wtrealm または entityID の RP と SP がすでにあることを表す。
	// Entra の RP か、どの Application に属するかを区別しない。
	problemProtocolAlreadyRegistered = contract.Problem("protocol_already_registered", "A relying party or service provider with this identifier already exists.")
)

// serviceProviderRegistered は、同じ entityID の SP がすでにあれば、その本文を返す。
func serviceProviderRegistered(err error) (contract.Body, bool) {
	if errors.Is(err, samlports.ErrServiceProviderAlreadyRegistered) {
		return problemProtocolAlreadyRegistered, true
	}
	return contract.Body{}, false
}

// invalidServiceProvider は、Saml が拒否した SP の設定であれば、その本文を返す。
// 長さの上限のエラーは分類せず、大域のエラー写像が 422 にする。
func invalidServiceProvider(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, samlports.ErrSigningCertificateRequired):
		return contract.Problem("invalid_request", "Specify a certificate for AuthnRequest signature verification."), true
	case errors.Is(err, samldomain.ErrInvalidIDPProfile), errors.Is(err, samldomain.ErrDedicatedIDPProfileCardinality):
		return contract.Problem("invalid_request", err.Error()), true
	}
	return contract.Body{}, false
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
