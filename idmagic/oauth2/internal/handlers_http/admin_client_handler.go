package handlers_http

import (
	"errors"
	"net/http"
	"slices"
	"time"

	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"

	clientusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/client/usecases"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	contract "github.com/ambi/idmagic/idmagic/shared/http/contract_http"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	"github.com/labstack/echo/v5"
)

type adminClientUpdateRequest struct {
	ClientName                        *string              `json:"client_name"`
	RedirectURIs                      *[]string            `json:"redirect_uris"`
	GrantTypes                        *[]spec.GrantType    `json:"grant_types"`
	ResponseTypes                     *[]spec.ResponseType `json:"response_types"`
	Scope                             *string              `json:"scope"`
	RequirePAR                        *bool                `json:"require_pushed_authorization_requests"`
	RequirePKCE                       *bool                `json:"require_pkce"`
	DpopBoundTokens                   *bool                `json:"dpop_bound_access_tokens"`
	BackChannelLogoutURI              *string              `json:"backchannel_logout_uri"`
	BackChannelLogoutSessionRequired  *bool                `json:"backchannel_logout_session_required"`
	FrontChannelLogoutURI             *string              `json:"frontchannel_logout_uri"`
	FrontChannelLogoutSessionRequired *bool                `json:"frontchannel_logout_session_required"`
}

type adminClientResponse struct {
	TenantID                           string                              `json:"tenant_id"`
	ClientID                           string                              `json:"client_id"`
	ClientName                         *string                             `json:"client_name,omitempty"`
	ClientType                         spec.ClientType                     `json:"client_type"`
	RedirectURIs                       []string                            `json:"redirect_uris"`
	GrantTypes                         []spec.GrantType                    `json:"grant_types"`
	ResponseTypes                      []spec.ResponseType                 `json:"response_types"`
	TokenEndpointAuthMethod            oauthdomain.TokenEndpointAuthMethod `json:"token_endpoint_auth_method"`
	Scope                              string                              `json:"scope"`
	JWKS                               map[string]any                      `json:"jwks,omitempty"`
	JwksURI                            *string                             `json:"jwks_uri,omitempty"`
	TlsClientAuthSubjectDN             *string                             `json:"tls_client_auth_subject_dn,omitempty"`
	IDTokenSignedResponseAlg           signingdomain.SignatureAlgorithm    `json:"id_token_signed_response_alg"`
	RequirePushedAuthorizationRequests bool                                `json:"require_pushed_authorization_requests"`
	RequirePKCE                        bool                                `json:"require_pkce"`
	DpopBoundAccessTokens              bool                                `json:"dpop_bound_access_tokens"`
	FapiProfile                        oauthdomain.FapiProfile             `json:"fapi_profile"`
	BackChannelLogoutURI               *string                             `json:"backchannel_logout_uri,omitempty"`
	BackChannelLogoutSessionRequired   bool                                `json:"backchannel_logout_session_required"`
	FrontChannelLogoutURI              *string                             `json:"frontchannel_logout_uri,omitempty"`
	FrontChannelLogoutSessionRequired  bool                                `json:"frontchannel_logout_session_required"`
	CreatedAt                          time.Time                           `json:"created_at"`
	UpdatedAt                          time.Time                           `json:"updated_at"`
}

const (
	listAdminOAuth2ClientsQuery        = "ListAdminOAuth2Clients"
	listAdminOAuth2ClientsDefaultLimit = support.DefaultPageLimit
	listAdminOAuth2ClientsMaxLimit     = support.MaxPageLimit
)

func (d Deps) handleListAdminOAuth2Clients(c *echo.Context) error {
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	tenantID := support.RequestTenantID(c)
	page, err := support.ParsePageRequest(c, d.PaginationCodec, tenantID, listAdminOAuth2ClientsQuery, listAdminOAuth2ClientsDefaultLimit, listAdminOAuth2ClientsMaxLimit)
	if err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", err.Error())
	}
	var clients []*oauthdomain.OAuth2Client
	if page.Direction == support.PageBackward {
		clients, err = d.ClientRepo.ListPageBefore(c.Request().Context(), tenantID, page.AfterID, page.Limit+1)
	} else {
		clients, err = d.ClientRepo.ListPage(c.Request().Context(), tenantID, page.AfterID, page.Limit+1)
	}
	if err != nil {
		return err
	}
	clients, hasPrevious, hasNext := support.TrimPage(clients, page)
	response := make([]adminClientResponse, len(clients))
	for i, client := range clients {
		response[i] = toAdminOAuth2ClientResponse(client)
	}
	if len(clients) > 0 {
		first := clients[0]
		last := clients[len(clients)-1]
		if err := support.SetPageLinks(c, d.PaginationCodec, d.Issuer, tenantID, listAdminOAuth2ClientsQuery,
			first.ClientID, first.ClientID, last.ClientID, last.ClientID, hasPrevious, hasNext); err != nil {
			return err
		}
	}
	return support.NoStoreJSON(c, http.StatusOK, map[string]any{"clients": response})
}

func (d Deps) handleGetAdminOAuth2Client(c *echo.Context) error {
	r := contract.GetAdminOAuth2Client{}
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	client, err := d.adminClientRepository().FindByID(
		c.Request().Context(), support.RequestTenantID(c), support.PathParam(c, "client_id"),
	)
	if err != nil {
		return err
	}
	if client == nil {
		return r.Status404(c, contract.Problem("client_not_found", "The client does not exist."))
	}
	return r.Status200(c, contract.ETagJSON(toAdminOAuth2ClientResponse(client)))
}

func (d Deps) handleCreateAdminOAuth2Client(c *echo.Context) error {
	r := contract.CreateAdminOAuth2Client{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return support.WithIdempotency(c, d.Deps, actor.ID, func(c *echo.Context) error {
		var req adminClientCreateRequest
		if err := support.DecodeJSON(c.Request(), &req); err != nil {
			return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
		}
		if req.ClientIDMetadataDocument != nil && req.describesClient() {
			return r.Status400(c, contract.Problem("invalid_client_metadata", "client_id_metadata_document can only be combined with scope."))
		}
		if err := validateRegisterClientRequest(&req.registerClientRequest); err != nil {
			return r.Status400(c, contract.Problem("invalid_client_metadata", err.Error()))
		}
		if req.JwksURI != nil {
			if err := tokens_jose.ValidateJWKSURI(*req.JwksURI); err != nil {
				return r.Status400(c, contract.Problem("invalid_client_metadata", err.Error()))
			}
		}
		registration := clientusecases.RegisterClientInput{
			ClientName: req.ClientName, ClientType: spec.ClientType(req.ClientType),
			RedirectURIs: req.RedirectURIs, TokenEndpointAuthMethod: oauthdomain.TokenEndpointAuthMethod(req.TokenEndpointAuthMethod),
			Scope: req.Scope, JWKS: req.JWKS, JwksURI: req.JwksURI,
			TlsClientAuthSubjectDN: req.TlsClientAuthSubjectDN, RequirePAR: req.RequirePAR,
			IDTokenSignedResponseAlg: req.IDTokenSignedResponseAlg,
			RequirePKCE:              req.RequirePKCE,
			DpopBoundAccessTokens:    req.DpopBoundAccessTokens, FapiProfile: oauthdomain.FapiProfile(req.FapiProfile),
			BackChannelLogoutURI: req.BackChannelLogoutURI, BackChannelLogoutSessionRequired: req.BackChannelLogoutSessionRequired,
			FrontChannelLogoutURI: req.FrontChannelLogoutURI, FrontChannelLogoutSessionRequired: req.FrontChannelLogoutSessionRequired,
		}
		for _, grant := range req.GrantTypes {
			registration.GrantTypes = append(registration.GrantTypes, spec.GrantType(grant))
		}
		for _, responseType := range req.ResponseTypes {
			registration.ResponseTypes = append(registration.ResponseTypes, spec.ResponseType(responseType))
		}
		result, err := clientusecases.CreateAdminOAuth2Client(c.Request().Context(), d.adminClientDeps(), clientusecases.CreateAdminOAuth2ClientInput{
			ActorUserID: actor.ID, ClientIDMetadataDocument: req.ClientIDMetadataDocument, Registration: registration, Now: clock.Now(),
		})
		if body, ok := invalidAdminClient(err); ok {
			return r.Status400(c, body)
		}
		if errors.Is(err, clientports.ErrClientAlreadyRegistered) {
			return r.Status409(c, contract.Problem("protocol_already_registered", "A client with this identifier already exists."))
		}
		if err != nil {
			return err
		}
		response := map[string]any{"client": toAdminOAuth2ClientResponse(result.Client)}
		if result.ClientSecret != "" {
			response["client_secret"] = result.ClientSecret
		}
		return r.Status201(c, contract.JSON(response))
	})
}

func (d Deps) handleUpdateAdminOAuth2Client(c *echo.Context) error {
	r := contract.UpdateAdminOAuth2Client{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req adminClientUpdateRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return r.Status400(c, contract.Problem("invalid_request", "The JSON request body is invalid."))
	}
	condition, err := support.ReadIfMatch(c)
	if err != nil {
		return err
	}
	client, err := clientusecases.UpdateAdminOAuth2Client(c.Request().Context(), d.adminClientDeps(), clientusecases.UpdateAdminOAuth2ClientInput{
		CheckCurrent: func(current *oauthdomain.OAuth2Client) error {
			return condition.Check(toAdminOAuth2ClientResponse(current))
		},
		ActorUserID: actor.ID, ClientID: support.PathParam(c, "client_id"), ClientName: req.ClientName,
		RedirectURIs: req.RedirectURIs, GrantTypes: req.GrantTypes, ResponseTypes: req.ResponseTypes,
		Scope: req.Scope, RequirePAR: req.RequirePAR, DpopBoundTokens: req.DpopBoundTokens,
		RequirePKCE:          req.RequirePKCE,
		BackChannelLogoutURI: req.BackChannelLogoutURI, BackChannelLogoutSessionRequired: req.BackChannelLogoutSessionRequired,
		FrontChannelLogoutURI: req.FrontChannelLogoutURI, FrontChannelLogoutSessionRequired: req.FrontChannelLogoutSessionRequired,
		Now: clock.Now(),
	})
	if body, ok := invalidAdminClient(err); ok {
		return r.Status400(c, body)
	}
	if body, ok := adminClientMissing(err); ok {
		return r.Status404(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status200(c, contract.ETagJSON(toAdminOAuth2ClientResponse(client)))
}

func (d Deps) handleDeleteAdminOAuth2Client(c *echo.Context) error {
	r := contract.DeleteAdminOAuth2Client{}
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	condition, err := support.ReadIfMatch(c)
	if err != nil {
		return err
	}
	err = clientusecases.DeleteAdminOAuth2Client(
		c.Request().Context(), d.adminClientDeps(), actor.ID, support.PathParam(c, "client_id"), clock.Now(),
		func(current *oauthdomain.OAuth2Client) error {
			return condition.Check(toAdminOAuth2ClientResponse(current))
		},
	)
	if body, ok := adminClientMissing(err); ok {
		return r.Status404(c, body)
	}
	if body, ok := adminClientProtected(err); ok {
		return r.Status409(c, body)
	}
	if err != nil {
		return err
	}
	return r.Status204(c, contract.NoContent())
}

func (d Deps) adminClientDeps() clientusecases.AdminOAuth2ClientDeps {
	return clientusecases.AdminOAuth2ClientDeps{ClientRepo: d.adminClientRepository(), ClientDeletion: d.ClientDeletion, Emit: d.Emit, QuotaRepo: d.QuotaRepo}
}

func (d Deps) adminClientRepository() oauthports.OAuth2ClientRepository {
	if d.AdminClientRepo != nil {
		return d.AdminClientRepo
	}
	return d.ClientRepo
}

// adminClientMissing は、対象のクライアントがなければ、その本文を返す。
func adminClientMissing(err error) (contract.Body, bool) {
	if errors.Is(err, clientusecases.ErrClientNotFound) {
		return contract.Problem("client_not_found", "The client does not exist."), true
	}
	return contract.Body{}, false
}

// adminClientProtected は、組み込みのクライアントか、アプリケーションが所有するクライアントを消そうとしていれば、その本文を返す。
func adminClientProtected(err error) (contract.Body, bool) {
	switch {
	case errors.Is(err, clientports.ErrFirstPartyClientProtected):
		return contract.Problem("first_party_client_protected", "IdMagic's built-in applications cannot be deleted."), true
	case errors.Is(err, clientusecases.ErrProtocolOwnedByApplication):
		return contract.Problem("application_owned_protocol", "Delete the Application to remove its associated client."), true
	}
	return contract.Body{}, false
}

// invalidAdminClient は、クライアントのメタデータが OAuth の規則に反していれば、その本文を返す。
// 割り当て量の超過（QuotaExceededError）は分類せず、共通のエラーハンドラーがほかの作成の経路と同じ 422 にする。
func invalidAdminClient(err error) (contract.Body, bool) {
	if oauthErr, ok := errors.AsType[*clientusecases.OAuthError](err); ok {
		return contract.Problem(oauthErr.Code, oauthErr.Description), true
	}
	return contract.Body{}, false
}

func toAdminOAuth2ClientResponse(client *oauthdomain.OAuth2Client) adminClientResponse {
	return adminClientResponse{
		TenantID: client.TenantID, ClientID: client.ClientID, ClientName: client.ClientName,
		ClientType: client.ClientType, RedirectURIs: slices.Clone(client.RedirectURIs),
		GrantTypes: slices.Clone(client.GrantTypes), ResponseTypes: slices.Clone(client.ResponseTypes),
		TokenEndpointAuthMethod: client.TokenEndpointAuthMethod, Scope: client.Scope,
		JWKS: client.JWKS, JwksURI: client.JwksURI, TlsClientAuthSubjectDN: client.TlsClientAuthSubjectDN,
		IDTokenSignedResponseAlg:           client.IDTokenSignedResponseAlg,
		RequirePushedAuthorizationRequests: client.RequirePushedAuthorizationRequests,
		RequirePKCE:                        client.RequirePKCE,
		DpopBoundAccessTokens:              client.DpopBoundAccessTokens, FapiProfile: client.FapiProfile,
		BackChannelLogoutURI:              client.BackChannelLogoutURI,
		BackChannelLogoutSessionRequired:  client.BackChannelLogoutSessionRequired,
		FrontChannelLogoutURI:             client.FrontChannelLogoutURI,
		FrontChannelLogoutSessionRequired: client.FrontChannelLogoutSessionRequired,
		CreatedAt:                         client.CreatedAt,
		UpdatedAt:                         client.UpdatedAt,
	}
}
