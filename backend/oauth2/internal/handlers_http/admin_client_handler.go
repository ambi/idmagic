package handlers_http

import (
	"errors"
	"net/http"
	"slices"
	"time"

	clientports "github.com/ambi/idmagic/backend/oauth2/client/ports"

	signingdomain "github.com/ambi/idmagic/backend/signingkeys/domain"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"

	clientusecases "github.com/ambi/idmagic/backend/oauth2/internal/client/usecases"
	support "github.com/ambi/idmagic/backend/shared/http/support_http"
	"github.com/ambi/idmagic/backend/shared/security/tokens_jose"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"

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
	if _, err := d.RequireAdmin(c); err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	client, err := d.ClientRepo.FindByID(
		c.Request().Context(), support.RequestTenantID(c), c.Param("client_id"),
	)
	if err != nil {
		return err
	}
	if client == nil {
		return d.writeAdminOAuth2ClientError(c, clientusecases.ErrClientNotFound)
	}
	return support.ETagJSON(c, http.StatusOK, toAdminOAuth2ClientResponse(client))
}

func (d Deps) handleCreateAdminOAuth2Client(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	return support.WithIdempotency(c, d.Deps, actor.ID, func(c *echo.Context) error {
		var req registerClientRequest
		if err := support.DecodeJSON(c.Request(), &req); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
		}
		if err := validateRegisterClientRequest(&req); err != nil {
			return support.WriteProblem(c, http.StatusBadRequest, "invalid_client_metadata", err.Error())
		}
		if req.JwksURI != nil {
			if err := tokens_jose.ValidateJWKSURI(*req.JwksURI); err != nil {
				return support.WriteProblem(c, http.StatusBadRequest, "invalid_client_metadata", err.Error())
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
			ActorUserID: actor.ID, Registration: registration, Now: time.Now().UTC(),
		})
		if err != nil {
			return d.writeAdminOAuth2ClientError(c, err)
		}
		response := map[string]any{"client": toAdminOAuth2ClientResponse(result.Client)}
		if result.ClientSecret != "" {
			response["client_secret"] = result.ClientSecret
		}
		return support.NoStoreJSON(c, http.StatusCreated, response)
	})
}

func (d Deps) handleUpdateAdminOAuth2Client(c *echo.Context) error {
	if err := d.VerifyBrowserRequest(c); err != nil {
		return err
	}
	actor, err := d.RequireAdmin(c)
	if err != nil {
		return d.WriteAdminAccessError(c, err)
	}
	var req adminClientUpdateRequest
	if err := support.DecodeJSON(c.Request(), &req); err != nil {
		return support.WriteProblem(c, http.StatusBadRequest, "invalid_request", "The JSON request body is invalid.")
	}
	condition, err := support.ReadIfMatch(c)
	if err != nil {
		return err
	}
	client, err := clientusecases.UpdateAdminOAuth2Client(c.Request().Context(), d.adminClientDeps(), clientusecases.UpdateAdminOAuth2ClientInput{
		CheckCurrent: func(current *oauthdomain.OAuth2Client) error {
			return condition.Check(toAdminOAuth2ClientResponse(current))
		},
		ActorUserID: actor.ID, ClientID: c.Param("client_id"), ClientName: req.ClientName,
		RedirectURIs: req.RedirectURIs, GrantTypes: req.GrantTypes, ResponseTypes: req.ResponseTypes,
		Scope: req.Scope, RequirePAR: req.RequirePAR, DpopBoundTokens: req.DpopBoundTokens,
		RequirePKCE:          req.RequirePKCE,
		BackChannelLogoutURI: req.BackChannelLogoutURI, BackChannelLogoutSessionRequired: req.BackChannelLogoutSessionRequired,
		FrontChannelLogoutURI: req.FrontChannelLogoutURI, FrontChannelLogoutSessionRequired: req.FrontChannelLogoutSessionRequired,
		Now: time.Now().UTC(),
	})
	if err != nil {
		return d.writeAdminOAuth2ClientError(c, err)
	}
	return support.ETagJSON(c, http.StatusOK, toAdminOAuth2ClientResponse(client))
}

func (d Deps) handleDeleteAdminOAuth2Client(c *echo.Context) error {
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
	if err := clientusecases.DeleteAdminOAuth2Client(
		c.Request().Context(), d.adminClientDeps(), actor.ID, c.Param("client_id"), time.Now().UTC(),
		func(current *oauthdomain.OAuth2Client) error {
			return condition.Check(toAdminOAuth2ClientResponse(current))
		},
	); err != nil {
		return d.writeAdminOAuth2ClientError(c, err)
	}
	c.Response().Header().Set("Cache-Control", "no-store")
	return c.NoContent(http.StatusNoContent)
}

func (d Deps) adminClientDeps() clientusecases.AdminOAuth2ClientDeps {
	return clientusecases.AdminOAuth2ClientDeps{ClientRepo: d.ClientRepo, ClientDeletion: d.ClientDeletion, Emit: d.Emit, QuotaRepo: d.QuotaRepo}
}

func (d Deps) writeAdminOAuth2ClientError(c *echo.Context, err error) error {
	if errors.Is(err, clientports.ErrFirstPartyClientProtected) {
		return support.WriteProblem(c, http.StatusConflict, "first_party_client_protected", "IdMagic's built-in applications cannot be deleted.")
	}
	if errors.Is(err, clientusecases.ErrClientNotFound) {
		return support.WriteProblem(c, http.StatusNotFound, "client_not_found", "The client does not exist.")
	}
	if errors.Is(err, clientusecases.ErrProtocolOwnedByApplication) {
		return support.WriteProblem(c, http.StatusConflict, "application_owned_protocol", "Delete the Application to remove its associated client.")
	}
	if oauthErr, ok := errors.AsType[*clientusecases.OAuthError](err); ok {
		return support.WriteProblem(c, http.StatusBadRequest, oauthErr.Code, oauthErr.Description)
	}
	// QuotaExceededError (wi-160) falls through to support_http.ErrorHandler
	// instead of being flattened into invalid_client_metadata/400 below, so it gets the
	// same stable quota_exceeded/422 response, logging, and metrics as every other
	// create path.
	if _, ok := errors.AsType[*tenancydomain.QuotaExceededError](err); ok {
		return err
	}
	return err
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
