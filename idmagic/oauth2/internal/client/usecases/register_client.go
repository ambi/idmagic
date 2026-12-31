// /register (RFC 7591 Dynamic Client Registration)
package usecases

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	clientdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/client/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type (
	RegisterClientInput  = clientports.RegisterClientInput
	RegisterClientResult = clientports.RegisterClientResult
)

type RegisterClientDeps struct {
	ClientRepo oauthports.OAuth2ClientRepository
	Emit       func(spec.DomainEvent)
	// QuotaRepo enforces the tenant's Hard Quota on oauth2_clients.
	// This single check covers both dynamic client registration (/register) and admin client creation
	// (CreateAdminOAuth2Client calls RegisterClient internally).
	// nil skips enforcement (wiring gaps in tests/tools); production bootstrap always sets it.
	QuotaRepo tenantports.QuotaRepository
}

func RegisterClient(ctx context.Context, deps RegisterClientDeps, in RegisterClientInput, now time.Time) (*RegisterClientResult, error) {
	if now.IsZero() {
		now = clock.Now()
	}
	if in.ClientType == "" {
		in.ClientType = spec.ClientConfidential
	}
	if len(in.GrantTypes) == 0 {
		in.GrantTypes = []spec.GrantType{spec.GrantAuthorizationCode}
	}
	// redirect 系グラント (authorization_code) のみ redirect_uri / code response_type を要求する。
	// client_credentials のみの M2M クライアントは redirect を持たない (RFC 6749 §3.1.2)。
	interactive := slices.Contains(in.GrantTypes, spec.GrantAuthorizationCode)
	if interactive && len(in.RedirectURIs) == 0 {
		return nil, NewOAuthError("invalid_redirect_uri", "redirect_uris is required")
	}
	if interactive && len(in.ResponseTypes) == 0 {
		in.ResponseTypes = []spec.ResponseType{spec.ResponseTypeCode}
	}
	if in.TokenEndpointAuthMethod == "" {
		if in.ClientType == spec.ClientPublic {
			in.TokenEndpointAuthMethod = oauthdomain.AuthMethodNone
		} else {
			in.TokenEndpointAuthMethod = oauthdomain.AuthMethodClientSecretBasic
		}
	}
	if in.TokenEndpointAuthMethod == oauthdomain.AuthMethodPrivateKeyJwt {
		candidate := oauthdomain.OAuth2Client{
			TenantID: tenancydomain.DefaultTenantID, ClientID: "validation", ClientType: in.ClientType,
			RedirectURIs:             []string{"https://validation.invalid/callback"},
			GrantTypes:               []spec.GrantType{spec.GrantClientCredentials},
			TokenEndpointAuthMethod:  oauthdomain.AuthMethodPrivateKeyJwt,
			JWKS:                     in.JWKS,
			JwksURI:                  in.JwksURI,
			IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
			FapiProfile:              oauthdomain.FapiNone,
			CreatedAt:                now,
			// 検証用の候補にも UpdatedAt を入れる。スキーマがこれを必須にして
			// いるので、欠けていると鍵の有無によらず候補が必ず落ち、どんな
			// private_key_jwt クライアントも登録できない。
			UpdatedAt: now,
		}
		if err := candidate.Validate(); err != nil {
			return nil, NewOAuthError("invalid_client_metadata", "private_key_jwt requires non-empty inline jwks")
		}
	}
	// 空の一覧はドメインで nil に揃える。応答と保存の列が `[]` を書く。
	var postLogoutRedirectURIs []string
	if len(in.PostLogoutRedirectURIs) > 0 {
		postLogoutRedirectURIs = slices.Clone(in.PostLogoutRedirectURIs)
	}
	// 新しい登録には HTTPS の戻り先だけを許す。保存値の不変条件は URL の形だけなので、
	// 移行で複製した既存の値はこの検査を経ない (REQ-OAUTH2-016)。
	for _, uri := range postLogoutRedirectURIs {
		if !clientdomain.ValidateLogoutURI(uri) {
			return nil, NewOAuthError("invalid_client_metadata",
				"post_logout_redirect_uris must be https with a host and must not contain userinfo or fragment")
		}
	}
	clientID, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	var secret string
	var secretHash *string
	usesSecret := in.TokenEndpointAuthMethod == oauthdomain.AuthMethodClientSecretBasic ||
		in.TokenEndpointAuthMethod == oauthdomain.AuthMethodClientSecretPost
	if in.ClientType == spec.ClientConfidential && usesSecret {
		s, err := generateOpaqueToken()
		if err != nil {
			return nil, err
		}
		secret = s
		ss := oauthdomain.HashClientSecret(s)
		secretHash = &ss
	}
	fapiProfile := in.FapiProfile
	if fapiProfile == "" {
		fapiProfile = oauthdomain.FapiNone
	}
	idTokenAlg := signingdomain.SigAlgRS256
	if in.IDTokenSignedResponseAlg != nil {
		idTokenAlg = *in.IDTokenSignedResponseAlg
	}
	scope := in.Scope
	if scope == "" {
		scope = defaultRegisteredScope(in.GrantTypes)
	}
	c := &oauthdomain.OAuth2Client{
		TenantID:                           tenantports.TenantID(ctx),
		ClientID:                           clientID,
		ClientSecretHash:                   secretHash,
		ClientType:                         in.ClientType,
		RedirectURIs:                       in.RedirectURIs,
		GrantTypes:                         in.GrantTypes,
		ResponseTypes:                      in.ResponseTypes,
		TokenEndpointAuthMethod:            in.TokenEndpointAuthMethod,
		Scope:                              scope,
		JWKS:                               in.JWKS,
		JwksURI:                            in.JwksURI,
		TlsClientAuthSubjectDN:             in.TlsClientAuthSubjectDN,
		IDTokenSignedResponseAlg:           idTokenAlg,
		RequirePushedAuthorizationRequests: in.RequirePAR,
		RequirePKCE:                        in.RequirePKCE,
		DpopBoundAccessTokens:              in.DpopBoundAccessTokens,
		FapiProfile:                        fapiProfile,
		BackChannelLogoutURI:               in.BackChannelLogoutURI,
		BackChannelLogoutSessionRequired:   in.BackChannelLogoutSessionRequired,
		FrontChannelLogoutURI:              in.FrontChannelLogoutURI,
		FrontChannelLogoutSessionRequired:  in.FrontChannelLogoutSessionRequired,
		PostLogoutRedirectURIs:             postLogoutRedirectURIs,
		CreatedAt:                          now,
		UpdatedAt:                          now,
	}
	if in.ClientName != "" {
		name := in.ClientName
		c.ClientName = &name
	}
	save := deps.ClientRepo.Create
	if secretHash != nil {
		credentialID, err := spec.NewUUIDv4()
		if err != nil {
			return nil, err
		}
		save = func(ctx context.Context, c *oauthdomain.OAuth2Client) error {
			return deps.ClientRepo.CreateWithSecret(ctx, c, oauthdomain.ClientSecretCredential{
				ID: credentialID, ClientID: clientID, SecretHash: *secretHash, CreatedAt: now,
			})
		}
	}
	if err := storeNewClient(ctx, deps, c, save); err != nil {
		return nil, err
	}
	emit(deps.Emit, &oauthdomain.ClientRegistered{At: now, TenantID: tenantports.TenantID(ctx), ClientID: clientID, ClientType: in.ClientType})
	return &RegisterClientResult{Client: c, ClientSecret: secret}, nil
}

// storeNewClient は登録経路に依存しないメタデータ検証と使用量の確保を所有する。save は c を保存する。
func storeNewClient(ctx context.Context, deps RegisterClientDeps, c *oauthdomain.OAuth2Client, save func(context.Context, *oauthdomain.OAuth2Client) error) error {
	if err := c.Validate(); err != nil {
		return NewOAuthError("invalid_client_metadata", err.Error())
	}
	if err := validateRedirectURIFragments(c.RedirectURIs); err != nil {
		return err
	}
	reservation, err := tenantports.ReserveQuota(ctx, deps.QuotaRepo, c.TenantID, tenancydomain.ResourceOAuth2Clients, 1)
	if qErr, ok := errors.AsType[*tenancydomain.QuotaExceededError](err); ok {
		emit(deps.Emit, &tenancydomain.QuotaExceeded{At: c.CreatedAt, TenantID: c.TenantID, Resource: qErr.Resource, HardLimit: true})
	}
	if err != nil {
		return err
	}
	defer reservation.Release(ctx)
	if err := save(ctx, c); err != nil {
		return err
	}
	reservation.Keep()
	return nil
}

// 保存時に入力の区切り文字を調べると、空のフラグメントも検出できる。
// 既存のクライアントは読み出して修正できるようにする。
func validateRedirectURIFragments(redirectURIs []string) error {
	for _, redirectURI := range redirectURIs {
		if strings.ContainsRune(redirectURI, '#') {
			return NewOAuthError("invalid_client_metadata", "redirect_uris must not contain a fragment")
		}
	}
	return nil
}

func CreateSeedClient(ctx context.Context, deps RegisterClientDeps, c *oauthdomain.OAuth2Client) error {
	existing, err := deps.ClientRepo.FindByID(ctx, c.TenantID, c.ClientID)
	if err != nil {
		return err
	}
	if existing != nil {
		return errors.New("seed client already exists")
	}
	if err := storeNewClient(ctx, deps, c, deps.ClientRepo.Create); err != nil {
		return err
	}
	emit(deps.Emit, &oauthdomain.AdminOAuth2ClientCreated{At: c.CreatedAt, TenantID: c.TenantID, ActorUserID: "seed", ClientID: c.ClientID})
	return nil
}

// defaultRegisteredScope は scope を省いた登録に保存するスコープである（REQ-OAUTH2-016）。discovery が広告する
// OIDC Core §5.4 の利用者情報のスコープと、リフレッシュトークンを使えるクライアントの offline_access（§11）に
// 限る。IdMagic 固有の idmagic.* と account:* は管理と本人の操作の権限なので、任意の登録者に既定で与えない。
func defaultRegisteredScope(grants []spec.GrantType) string {
	scope := "openid profile email address phone"
	if slices.Contains(grants, spec.GrantRefreshToken) {
		scope += " offline_access"
	}
	return scope
}
