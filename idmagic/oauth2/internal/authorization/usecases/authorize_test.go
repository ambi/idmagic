package usecases

import (
	"cmp"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"

	"github.com/ambi/idmagic/idmagic/shared/spec"
)

func newAuthorizeDeps(t *testing.T, requirePAR bool) AuthorizeDeps {
	t.Helper()
	repo := pgstore.NewClientRepository(t)
	repo.Seed(&oauthdomain.OAuth2Client{
		ClientID: "client", ClientType: spec.ClientPublic,
		RedirectURIs: []string{"https://client.example/cb"},
		GrantTypes:   []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes: []spec.ResponseType{
			spec.ResponseTypeCode,
		},
		TokenEndpointAuthMethod:            oauthdomain.AuthMethodNone,
		Scope:                              "openid profile",
		IDTokenSignedResponseAlg:           signingdomain.SigAlgPS256,
		RequirePushedAuthorizationRequests: requirePAR,
		FapiProfile:                        oauthdomain.FapiNone,
		CreatedAt:                          time.Now(),
	})
	return AuthorizeDeps{
		ClientRepo: repo, RequestStore: pgstore.NewAuthorizationRequestStore(t),
	}
}

func validAuthorizeInput() AuthorizeRequestInput {
	return AuthorizeRequestInput{
		ClientID: "client", RedirectURI: "https://client.example/cb",
		ResponseType: "code", Scope: "openid",
		CodeChallenge: "challenge", CodeChallengeMethod: "S256",
	}
}

//spec:covers REQ-OAUTH2-005, FAPI2-PAR-PKCE: 設定の有無とクライアント種別による必須条件、任意利用時の S256 制約を検証する。
func TestAuthorizePKCEPolicy(t *testing.T) {
	for _, tt := range []struct {
		name              string
		clientType        spec.ClientType
		fapi              oauthdomain.FapiProfile
		required          bool
		unauthenticated   bool
		challenge, method string
		wantError         bool
	}{
		{name: "confidential omitted", clientType: spec.ClientConfidential},
		{name: "confidential opt in", clientType: spec.ClientConfidential, required: true, wantError: true},
		{name: "confidential opt in S256", clientType: spec.ClientConfidential, required: true, challenge: "challenge", method: "S256"},
		{name: "public cannot opt out", clientType: spec.ClientPublic, wantError: true},
		{name: "unauthenticated cannot opt out", clientType: spec.ClientConfidential, unauthenticated: true, wantError: true},
		{name: "public S256", clientType: spec.ClientPublic, challenge: "challenge", method: "S256"},
		{name: "FAPI cannot opt out", clientType: spec.ClientConfidential, fapi: oauthdomain.FapiSecurityProfileV2, wantError: true},
		{name: "FAPI S256", clientType: spec.ClientConfidential, fapi: oauthdomain.FapiSecurityProfileV2, challenge: "challenge", method: "S256"},
		{name: "optional S256", clientType: spec.ClientConfidential, challenge: "challenge", method: "S256"},
		{name: "optional plain rejected", clientType: spec.ClientConfidential, challenge: "challenge", method: "plain", wantError: true},
		{name: "optional missing method", clientType: spec.ClientConfidential, challenge: "challenge", wantError: true},
		{name: "optional missing challenge", clientType: spec.ClientConfidential, method: "S256", wantError: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx := testing_tenant.Default(t.Context())
			deps := newAuthorizeDeps(t, false)
			client, err := deps.ClientRepo.FindByID(ctx, tenantports.TenantID(ctx), "client")
			if err != nil || client == nil {
				t.Fatalf("client=%+v err=%v", client, err)
			}
			client.ClientType, client.FapiProfile, client.RequirePKCE = tt.clientType, cmp.Or(tt.fapi, oauthdomain.FapiNone), tt.required
			if tt.clientType == spec.ClientConfidential && !tt.unauthenticated {
				client.TokenEndpointAuthMethod = oauthdomain.AuthMethodClientSecretBasic
				if tt.fapi == oauthdomain.FapiSecurityProfileV2 {
					client.TokenEndpointAuthMethod = oauthdomain.AuthMethodPrivateKeyJwt
					client.JWKS = map[string]any{"keys": []any{map[string]any{"kty": "RSA", "kid": "unused", "n": "AQAB", "e": "AQAB"}}}
				}
			}
			if err := testing_oauth2.PutClient(ctx, deps.ClientRepo, client); err != nil {
				t.Fatal(err)
			}
			in := validAuthorizeInput()
			in.CodeChallenge, in.CodeChallengeMethod, in.ParUsed = tt.challenge, tt.method, true
			out, err := Authorize(ctx, deps, in)
			if tt.wantError {
				if oauth, ok := errors.AsType[*OAuthError](err); !ok || oauth.Code != "invalid_request" || out != nil {
					t.Fatalf("authorization=%+v err=%v", out, err)
				}
				return
			}
			if err != nil || out == nil {
				t.Fatalf("authorization=%+v err=%v", out, err)
			}
			if out.Request.CodeChallenge != tt.challenge || string(out.Request.CodeChallengeMethod) != tt.method {
				t.Fatalf("saved PKCE=%q/%q", out.Request.CodeChallenge, out.Request.CodeChallengeMethod)
			}
		})
	}
}

func TestAuthorizeRejectsUndeclaredScope(t *testing.T) {
	in := validAuthorizeInput()
	in.Scope = "openid admin"
	if _, err := Authorize(testing_tenant.Default(context.Background()), newAuthorizeDeps(t, false), in); err == nil {
		t.Fatal("expected invalid_scope")
	}
}

func TestAuthorizeRequiresPARWhenConfigured(t *testing.T) {
	in := validAuthorizeInput()
	if _, err := Authorize(testing_tenant.Default(context.Background()), newAuthorizeDeps(t, true), in); err == nil {
		t.Fatal("expected PAR requirement rejection")
	}
	in.ParUsed = true
	in.ParRequestURI = "urn:ietf:params:oauth:request_uri:test"
	if _, err := Authorize(testing_tenant.Default(context.Background()), newAuthorizeDeps(t, true), in); err != nil {
		t.Fatalf("PAR request rejected: %v", err)
	}
}

func TestAuthorizePersistsPromptAndMaxAge(t *testing.T) {
	in := validAuthorizeInput()
	in.Prompt = "login"
	maxAge := 30
	in.MaxAge = &maxAge
	out, err := Authorize(testing_tenant.Default(context.Background()), newAuthorizeDeps(t, false), in)
	if err != nil {
		t.Fatal(err)
	}
	if out.Request.Prompt == nil || *out.Request.Prompt != "login" {
		t.Fatal("prompt was not persisted")
	}
	if out.Request.MaxAge == nil || *out.Request.MaxAge != maxAge {
		t.Fatal("max_age was not persisted")
	}
}

// newFapi2AuthorizeDeps は プロファイルの選択だけが違うクライアントを 1 件置く。
// RequirePushedAuthorizationRequests は false のままなので、PAR が必須になった
// 場合その理由はプロファイルの選択しかない。
func newFapi2AuthorizeDeps(t *testing.T, profile oauthdomain.FapiProfile) AuthorizeDeps {
	t.Helper()
	repo := pgstore.NewClientRepository(t)
	repo.Seed(&oauthdomain.OAuth2Client{
		ClientID: "client", ClientType: spec.ClientConfidential,
		RedirectURIs:                       []string{"https://client.example/cb"},
		GrantTypes:                         []spec.GrantType{spec.GrantAuthorizationCode},
		ResponseTypes:                      []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:            oauthdomain.AuthMethodPrivateKeyJwt,
		Scope:                              "openid profile",
		IDTokenSignedResponseAlg:           signingdomain.SigAlgPS256,
		RequirePushedAuthorizationRequests: false,
		FapiProfile:                        profile,
		CreatedAt:                          time.Now(),
	})
	return AuthorizeDeps{
		ClientRepo: repo, RequestStore: pgstore.NewAuthorizationRequestStore(t),
	}
}

// 認可リクエストを通せないことを固定する。クライアント個別の PAR 設定は false の
// ままなので、拒否の理由はプロファイルの選択だけである。
//
//spec:covers FAPI2-PAR-PKCE: プロファイルを選択しただけのクライアントが、PAR を経由しない
func TestAuthorizeRequiresPARFromFapi2Clients(t *testing.T) {
	in := validAuthorizeInput()
	if _, err := Authorize(testing_tenant.Default(context.Background()), newFapi2AuthorizeDeps(t, oauthdomain.FapiSecurityProfileV2), in); err == nil {
		t.Fatal("プロファイルを選んだクライアントの PAR 無しリクエストが通った")
	}

	// PAR を経由すれば同じリクエストが保存まで進む。拒否だけを読むと、プロファイル
	// ごと通さない実装と区別できない。
	in.ParUsed = true
	in.ParRequestURI = "urn:ietf:params:oauth:request_uri:test"
	if _, err := Authorize(testing_tenant.Default(context.Background()), newFapi2AuthorizeDeps(t, oauthdomain.FapiSecurityProfileV2), in); err != nil {
		t.Fatalf("PAR 経由の FAPI クライアントが拒否された: %v", err)
	}

	// 対照: プロファイル以外がすべて同じクライアントは PAR 無しで通る。ここが落ちる
	// なら、制約は FAPI ではなく全クライアントに掛かっている (FAPI2-PROFILE-SELECTION)。
	control := validAuthorizeInput()
	if _, err := Authorize(testing_tenant.Default(context.Background()), newFapi2AuthorizeDeps(t, oauthdomain.FapiNone), control); err != nil {
		t.Fatalf("プロファイルを選んでいないクライアントまで PAR を求められた: %v", err)
	}
}

//spec:covers REQ-OAUTH2-005: redirect_uri が登録値に決まった後の拒否だけを、redirect_uri と state を持つ RedirectedAuthorizationError で返す。
func TestAuthorizeRedirectsOnlyRefusalsAfterTheRedirectURIIsKnown(t *testing.T) {
	ctx := testing_tenant.Default(t.Context())
	for _, tt := range []struct {
		name         string
		mutate       func(*AuthorizeRequestInput)
		wantCode     string
		wantRedirect bool
	}{
		{name: "client_id がない", mutate: func(in *AuthorizeRequestInput) { in.ClientID = "" }, wantCode: "invalid_request"},
		{name: "未知のクライアント", mutate: func(in *AuthorizeRequestInput) { in.ClientID = "unknown" }, wantCode: "invalid_client"},
		{name: "未登録の redirect_uri", mutate: func(in *AuthorizeRequestInput) { in.RedirectURI = "https://evil.example/cb" }, wantCode: "invalid_request"},
		{name: "未登録の redirect_uri は先に渡された拒否より先に判定する", mutate: func(in *AuthorizeRequestInput) {
			in.RedirectURI = "https://evil.example/cb"
			in.Rejection = NewOAuthError("invalid_request", "nonce must occur exactly once")
		}, wantCode: "invalid_request"},
		{name: "先に渡された拒否", mutate: func(in *AuthorizeRequestInput) {
			in.Rejection = NewOAuthError("invalid_request", "nonce must occur exactly once")
		}, wantCode: "invalid_request", wantRedirect: true},
		{name: "response_type が code でない", mutate: func(in *AuthorizeRequestInput) { in.ResponseType = "token" }, wantCode: "unsupported_response_type", wantRedirect: true},
		{name: "PKCE の method が S256 でない", mutate: func(in *AuthorizeRequestInput) { in.CodeChallengeMethod = "plain" }, wantCode: "invalid_request", wantRedirect: true},
		{name: "登録していないスコープ", mutate: func(in *AuthorizeRequestInput) { in.Scope = "openid phone" }, wantCode: "invalid_scope", wantRedirect: true},
		{name: "prompt の誤り", mutate: func(in *AuthorizeRequestInput) { in.Prompt = "none login" }, wantCode: "invalid_request", wantRedirect: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			in := validAuthorizeInput()
			in.StateParam = "opaque-state"
			tt.mutate(&in)
			_, err := Authorize(ctx, newAuthorizeDeps(t, false), in) //nolint:contextcheck // DB はテストの文脈から自分の文脈を作る。
			var oauthErr *OAuthError
			if !errors.As(err, &oauthErr) || oauthErr.Code != tt.wantCode {
				t.Fatalf("err=%v, want %s", err, tt.wantCode)
			}
			redirected, ok := errors.AsType[*RedirectedAuthorizationError](err)
			if ok != tt.wantRedirect {
				t.Fatalf("redirected=%v, want %v (err=%v)", ok, tt.wantRedirect, err)
			}
			if ok && (redirected.RedirectURI != "https://client.example/cb" || redirected.State == nil || *redirected.State != "opaque-state") {
				t.Fatalf("redirect_uri=%q state=%v", redirected.RedirectURI, redirected.State)
			}
		})
	}
}
