// /register (RFC 7591 Dynamic Client Registration)
package handlers_http

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"

	clientusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/client/usecases"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/labstack/echo/v5"
)

// dynamicRegistrationRequest は /register だけが受け付けるメタデータを、管理 API と共有する項目に足す。
// post_logout_redirect_uris は管理 API の契約にないので、共有の型へ置かない。
type dynamicRegistrationRequest struct {
	registerClientRequest
	PostLogoutRedirectURIs []string `json:"post_logout_redirect_uris"`
}

func (d Deps) handleRegisterClient(c *echo.Context) error {
	var req dynamicRegistrationRequest
	if err := c.Bind(&req); err != nil {
		return writeOAuthRequestError(c, clientusecases.NewOAuthError("invalid_request", err.Error()))
	}
	if err := validateRegisterClientRequest(&req.registerClientRequest); err != nil {
		return writeOAuthRequestError(c, clientusecases.NewOAuthError("invalid_client_metadata", err.Error()))
	}
	if req.JwksURI != nil {
		if err := tokens_jose.ValidateJWKSURI(*req.JwksURI); err != nil {
			return writeOAuthRequestError(c, clientusecases.NewOAuthError("invalid_client_metadata", err.Error()))
		}
	}
	// SSF のスコープは、テナントのすべての失効を外部へ渡す許可なので、管理者だけが与える (REQ-OAUTH2-141)。
	if slices.ContainsFunc(strings.Fields(req.Scope), spec.IsSsfScope) {
		return writeOAuthRequestError(c, clientusecases.NewOAuthError("invalid_client_metadata", "ssf scopes require administrator registration"))
	}
	in := clientusecases.RegisterClientInput{
		ClientName:                        req.ClientName,
		ClientType:                        spec.ClientType(req.ClientType),
		RedirectURIs:                      req.RedirectURIs,
		TokenEndpointAuthMethod:           oauthdomain.TokenEndpointAuthMethod(req.TokenEndpointAuthMethod),
		Scope:                             req.Scope,
		JWKS:                              req.JWKS,
		JwksURI:                           req.JwksURI,
		TlsClientAuthSubjectDN:            req.TlsClientAuthSubjectDN,
		IDTokenSignedResponseAlg:          req.IDTokenSignedResponseAlg,
		RequirePAR:                        req.RequirePAR,
		RequirePKCE:                       req.RequirePKCE,
		DpopBoundAccessTokens:             req.DpopBoundAccessTokens,
		FapiProfile:                       oauthdomain.FapiProfile(req.FapiProfile),
		BackChannelLogoutURI:              req.BackChannelLogoutURI,
		BackChannelLogoutSessionRequired:  req.BackChannelLogoutSessionRequired,
		FrontChannelLogoutURI:             req.FrontChannelLogoutURI,
		FrontChannelLogoutSessionRequired: req.FrontChannelLogoutSessionRequired,
		PostLogoutRedirectURIs:            req.PostLogoutRedirectURIs,
	}
	for _, g := range req.GrantTypes {
		in.GrantTypes = append(in.GrantTypes, spec.GrantType(g))
	}
	for _, r := range req.ResponseTypes {
		in.ResponseTypes = append(in.ResponseTypes, spec.ResponseType(r))
	}
	result, err := clientusecases.RegisterClient(c.Request().Context(), clientusecases.RegisterClientDeps{
		ClientRepo: d.ClientRepo, Emit: d.Emit, QuotaRepo: d.QuotaRepo,
	}, in, clock.Now())
	if err != nil {
		// QuotaExceededError bypasses the RFC 7591 error mapping (writeOAuthRequestError
		// only understands *usecases.OAuthError and would otherwise flatten a
		// quota rejection into a generic 500) so it gets the same stable
		// quota_exceeded response, logging, and metrics as every other create
		// path (support_http.ErrorHandler).
		if _, ok := errors.AsType[*tenancydomain.QuotaExceededError](err); ok {
			return err
		}
		return writeOAuthRequestError(c, err)
	}
	resp := map[string]any{
		"client_id":                             result.Client.ClientID,
		"id_token_signed_response_alg":          result.Client.IDTokenSignedResponseAlg,
		"client_id_issued_at":                   result.Client.CreatedAt.Unix(),
		"client_type":                           result.Client.ClientType,
		"redirect_uris":                         result.Client.RedirectURIs,
		"grant_types":                           result.Client.GrantTypes,
		"response_types":                        result.Client.ResponseTypes,
		"token_endpoint_auth_method":            result.Client.TokenEndpointAuthMethod,
		"scope":                                 result.Client.Scope,
		"require_pkce":                          result.Client.RequirePKCE,
		"require_pushed_authorization_requests": result.Client.RequirePushedAuthorizationRequests,
		"dpop_bound_access_tokens":              result.Client.DpopBoundAccessTokens,
		"fapi_profile":                          result.Client.FapiProfile,
		"backchannel_logout_session_required":   result.Client.BackChannelLogoutSessionRequired,
		"frontchannel_logout_session_required":  result.Client.FrontChannelLogoutSessionRequired,
		"post_logout_redirect_uris":             emptyIfNil(result.Client.PostLogoutRedirectURIs),
	}
	if result.Client.ClientName != nil {
		resp["client_name"] = *result.Client.ClientName
	}
	if result.Client.BackChannelLogoutURI != nil {
		resp["backchannel_logout_uri"] = *result.Client.BackChannelLogoutURI
	}
	if result.Client.FrontChannelLogoutURI != nil {
		resp["frontchannel_logout_uri"] = *result.Client.FrontChannelLogoutURI
	}
	if result.Client.JWKS != nil {
		resp["jwks"] = result.Client.JWKS
	}
	if result.Client.JwksURI != nil {
		resp["jwks_uri"] = *result.Client.JwksURI
	}
	if result.Client.TlsClientAuthSubjectDN != nil {
		resp["tls_client_auth_subject_dn"] = *result.Client.TlsClientAuthSubjectDN
	}
	if result.ClientSecret != "" {
		resp["client_secret"] = result.ClientSecret
		// 登録時の資格情報は期限を持たない。RFC 7592 の更新の経路がないので、期限を付けると再登録しかなくなる。
		resp["client_secret_expires_at"] = 0
	}
	return c.JSON(http.StatusCreated, resp)
}

// emptyIfNil は省いた一覧を応答で null でなく [] と書く。契約がこの項目を必須の配列とするためである。
func emptyIfNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}
