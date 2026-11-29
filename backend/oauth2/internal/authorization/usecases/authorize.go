// Package usecases: OAuth2 ユースケース層。
//
// authorize / login / token のエンドポイント間で共有される最小限の振る舞いを
// 純粋に表現する。HTTP 依存は持たない。
package usecases

import (
	"context"
	"slices"
	"strings"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	authorizationdomain "github.com/ambi/idmagic/backend/oauth2/internal/authorization/domain"

	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// =====================================================================
// /authorize 受付
// =====================================================================

type AuthorizeRequestInput struct {
	ClientID            string
	RedirectURI         string
	ResponseType        string
	Scope               string
	StateParam          string
	Nonce               string
	CodeChallenge       string
	CodeChallengeMethod string
	Prompt              string
	MaxAge              *int
	ACRValues           string
	ParUsed             bool
	ParRequestURI       string
	// AuthorizationDetailsRaw は RFC 9396 の authorization_details の JSON 文字列。
	// 拒否を登録済みのクライアントの名で記録するため、クライアントを確かめた後で解析する。
	AuthorizationDetailsRaw string
	// Resource は RFC 8707 resource indicator。form/query の resource は複数
	// 指定され得るため slice で受ける (単一値以外は invalid_target)。
	Resource []string
	// UnsupportedRequestObject は、要求が対応しない request object を渡したときに返すエラーコード
	// (OIDC Core §6.1 の request_not_supported、§6.2 の request_uri_not_supported)。渡していなければ空。
	UnsupportedRequestObject string
}

// RedirectedAuthorizationError は、登録済みの redirect_uri を確定した後に見つけた拒否である。
// HTTP の層はこれを state と発行者の識別子付きで RedirectURI へ返す。
type RedirectedAuthorizationError struct {
	*OAuthError
	RedirectURI string
	State       *string
}

func (e *RedirectedAuthorizationError) Unwrap() error { return e.OAuthError }

type AuthorizeRequestOutput struct {
	Request *oauthdomain.AuthorizationRequest
	Client  *oauthdomain.OAuth2Client
}

type AuthorizeDeps struct {
	ClientRepo            oauthports.OAuth2ClientRepository
	RequestStore          oauthports.AuthorizationRequestStore
	AuthzDetailTypeRepo   oauthports.AuthorizationDetailTypeRepository
	McpResourceServerRepo oauthports.McpResourceServerRepository
	Emit                  func(spec.DomainEvent)
}

// Authorize は /authorize のリクエスト検証と保存を行う。
// PKCE の必須条件はクライアントが所有し、利用するときは S256 だけを受け入れる。
func Authorize(ctx context.Context, deps AuthorizeDeps, in AuthorizeRequestInput) (*AuthorizeRequestOutput, error) {
	if in.ClientID == "" {
		return nil, NewOAuthError("invalid_request", "client_id is required")
	}
	if in.ResponseType != "code" {
		return nil, NewOAuthError("unsupported_response_type", "only code is supported")
	}
	tenantID := tenantports.TenantID(ctx)
	client, err := deps.ClientRepo.FindByID(ctx, tenantID, in.ClientID)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, NewOAuthError("invalid_client", "unknown client_id")
	}
	if client.MustUsePKCE() || in.CodeChallenge != "" || in.CodeChallengeMethod != "" {
		if in.CodeChallenge == "" {
			return nil, NewOAuthError("invalid_request", "code_challenge is required")
		}
		if in.CodeChallengeMethod != "S256" {
			return nil, NewOAuthError("invalid_request", "code_challenge_method must be S256")
		}
	}
	requestedScopes := strings.Fields(defaultScope(in.Scope))
	redirectURI, err := authorizationdomain.ResolveRedirectURI(
		client.RedirectURIs, in.RedirectURI, slices.Contains(requestedScopes, "openid"))
	if err != nil {
		return nil, NewOAuthError("invalid_request", err.Error())
	}
	if in.UnsupportedRequestObject != "" {
		return nil, &RedirectedAuthorizationError{
			OAuthError:  NewOAuthError(in.UnsupportedRequestObject, "request objects are not supported"),
			RedirectURI: redirectURI, State: optional(in.StateParam),
		}
	}
	if !slices.Contains(client.GrantTypes, spec.GrantAuthorizationCode) {
		return nil, NewOAuthError("unauthorized_client", "authorization_code grant is not declared")
	}
	allowedScopes := strings.Fields(client.Scope)
	for _, scope := range requestedScopes {
		if !slices.Contains(allowedScopes, scope) {
			return nil, NewOAuthError("invalid_scope", "contains undeclared scope")
		}
	}
	if client.MustUsePushedAuthorizationRequests() && !in.ParUsed {
		return nil, NewOAuthError("invalid_request", "this client requires PAR")
	}
	if in.Prompt != "" {
		prompt, err := oauthdomain.ParsePromptTokens(in.Prompt)
		if err != nil {
			return nil, NewOAuthError("invalid_request", err.Error())
		}
		in.Prompt = prompt.Canonical()
	}

	// RFC 9396 authorization_details: 登録済み type に対し fail-closed 検証。
	details, err := acceptAuthorizationDetails(ctx, deps.AuthzDetailTypeRepo, deps.Emit, detailsRequest{
		ClientID: in.ClientID, Raw: in.AuthorizationDetailsRaw, Now: time.Now(),
	})
	if err != nil {
		return nil, err
	}

	// RFC 8707 resource indicator: 登録済み Active な McpResourceServer に限定する。
	mcp, err := ResolveResourceIndicator(ctx, deps.McpResourceServerRepo, tenantID, in.Resource, requestedScopes)
	if err != nil {
		emit(deps.Emit, &oauthdomain.ResourceAudienceRejected{At: time.Now().UTC(), TenantID: tenantID, ClientID: in.ClientID, Reason: errorCode(err)})
		return nil, err
	}
	var resource *string
	if mcp != nil {
		resource = &mcp.Resource
	}

	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	req := &oauthdomain.AuthorizationRequest{
		TenantID:             tenantID,
		ID:                   id,
		State:                spec.AuthFlowReceived,
		ClientID:             in.ClientID,
		RedirectURI:          redirectURI,
		RedirectURIOmitted:   in.RedirectURI == "",
		ResponseType:         spec.ResponseTypeCode,
		Scope:                strings.Join(requestedScopes, " "),
		StateParam:           optional(in.StateParam),
		Nonce:                optional(in.Nonce),
		CodeChallenge:        in.CodeChallenge,
		CodeChallengeMethod:  spec.CodeChallengeMethod(in.CodeChallengeMethod),
		Prompt:               optional(in.Prompt),
		MaxAge:               in.MaxAge,
		ACRValues:            optional(in.ACRValues),
		ParRequestURI:        optional(in.ParRequestURI),
		AuthorizationDetails: details,
		Resource:             resource,
		CreatedAt:            now,
		ExpiresAt:            now.Add(10 * time.Minute),
	}
	if err := req.Validate(); err != nil {
		return nil, NewOAuthError("invalid_request", err.Error())
	}
	if err := deps.RequestStore.Save(ctx, req); err != nil {
		return nil, err
	}
	return &AuthorizeRequestOutput{Request: req, Client: client}, nil
}

func defaultScope(s string) string {
	if strings.TrimSpace(s) == "" {
		return "openid"
	}
	return s
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
