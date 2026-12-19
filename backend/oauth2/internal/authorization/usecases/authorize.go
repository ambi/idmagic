// Package usecases: OAuth2 ユースケース層。
//
// authorize / login / token のエンドポイント間で共有される最小限の振る舞いを
// 純粋に表現する。HTTP 依存は持たない。
package usecases

import (
	"context"
	"errors"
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
	// ResponseMode は呼び出し元が検証した応答方式である。空は query を表す。
	ResponseMode spec.ResponseMode
	// AuthorizationDetailsRaw は RFC 9396 の authorization_details の JSON 文字列。
	// 拒否を登録済みのクライアントの名で記録するため、クライアントを確かめた後で解析する。
	AuthorizationDetailsRaw string
	// Resource は RFC 8707 resource indicator。form/query の resource は複数
	// 指定され得るため slice で受ける (単一値以外は invalid_target)。
	Resource []string
	// Rejection は、呼び出し元が要求の解析で見つけた拒否である（単一値のパラメーターの重複、
	// max_age の解析、対応しない request object など）。redirect_uri を確定してから返すので、
	// client_id か redirect_uri の誤りがあればそちらを先に返す。なければ nil。
	Rejection *OAuthError
}

// RedirectedAuthorizationError は、登録済みの redirect_uri を確定した後に見つけた拒否である。
// RFC 6749 §4.1.2.1 に従い、HTTP の層はこれを state と発行者の識別子付きで RedirectURI へ返す。
// 確定する前の拒否は、リダイレクト先を信頼できないので素の OAuthError で返す。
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
	client, err := deps.ClientRepo.FindByID(ctx, tenantports.TenantID(ctx), in.ClientID)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, NewOAuthError("invalid_client", "unknown client_id")
	}
	requestedScopes, err := requestedScopesOf(ctx, deps.McpResourceServerRepo, client, in)
	if err != nil {
		return nil, err
	}
	redirectURI, err := authorizationdomain.ResolveRedirectURI(
		client.RedirectURIs, in.RedirectURI, slices.Contains(requestedScopes, "openid"))
	if err != nil {
		return nil, NewOAuthError("invalid_request", err.Error())
	}
	out, err := authorizeForKnownRedirectURI(ctx, deps, in, client, redirectURI, requestedScopes)
	if oauthErr, ok := errors.AsType[*OAuthError](err); ok {
		return nil, &RedirectedAuthorizationError{OAuthError: oauthErr, RedirectURI: redirectURI, State: optional(in.StateParam)}
	}
	return out, err
}

// authorizeForKnownRedirectURI は、redirect_uri を確定した後の検証と保存である。ここで返す OAuthError は、
// 呼び出し元がすべて redirect_uri へのリダイレクトにする。
func authorizeForKnownRedirectURI(
	ctx context.Context, deps AuthorizeDeps, in AuthorizeRequestInput,
	client *oauthdomain.OAuth2Client, redirectURI string, requestedScopes []string,
) (*AuthorizeRequestOutput, error) {
	tenantID := tenantports.TenantID(ctx)
	if in.Rejection != nil {
		return nil, in.Rejection
	}
	if in.ResponseType != "code" {
		return nil, NewOAuthError("unsupported_response_type", "only code is supported")
	}
	if client.MustUsePKCE() || in.CodeChallenge != "" || in.CodeChallengeMethod != "" {
		if in.CodeChallenge == "" {
			return nil, NewOAuthError("invalid_request", "code_challenge is required")
		}
		if in.CodeChallengeMethod != "S256" {
			return nil, NewOAuthError("invalid_request", "code_challenge_method must be S256")
		}
	}
	if !slices.Contains(client.GrantTypes, spec.GrantAuthorizationCode) {
		return nil, NewOAuthError("unauthorized_client", "authorization_code grant is not declared")
	}
	allowedScopes := strings.Fields(client.Scope)
	for _, scope := range requestedScopes {
		// 段階のスコープはクライアントの登録の外でも要求でき、接続先の割当で絞る (REQ-OAUTH2-124)。
		if !slices.Contains(allowedScopes, scope) && !spec.IsMcpTierScope(scope) {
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
	if mcp == nil && slices.ContainsFunc(requestedScopes, spec.IsMcpTierScope) {
		return nil, NewOAuthError("invalid_scope", "tier scopes require a resource")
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
		ResponseMode:         in.ResponseMode,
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

// requestedScopesOf は認可要求が求めるスコープを返す。scope を省いた要求は、resource が
// 有効な MCP のリソースサーバーを一つだけ指せばそのリソースからデフォルトを決め (REQ-OAUTH2-054)、
// resource もなければ openid とする (REQ-OAUTH2-005)。resource を解決できなければ空を返し、
// 続く resource の照合に invalid_target を返させる。
func requestedScopesOf(
	ctx context.Context, repo oauthports.McpResourceServerRepository,
	client *oauthdomain.OAuth2Client, in AuthorizeRequestInput,
) ([]string, error) {
	if scopes := strings.Fields(in.Scope); len(scopes) > 0 {
		return scopes, nil
	}
	resources := slices.DeleteFunc(slices.Clone(in.Resource), func(value string) bool { return value == "" })
	if len(resources) == 0 {
		return []string{"openid"}, nil
	}
	if len(resources) > 1 || repo == nil {
		return nil, nil
	}
	mcp, err := repo.FindByResource(ctx, tenantports.TenantID(ctx), resources[0])
	if err != nil || mcp == nil || !mcp.IsActive() {
		return nil, err
	}
	return mcp.DefaultScopesFor(*client), nil
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}
