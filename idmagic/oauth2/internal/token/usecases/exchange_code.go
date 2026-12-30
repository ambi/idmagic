package usecases

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/security/entropy"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	logoutdomain "github.com/ambi/idmagic/idmagic/oauth2/internal/logout/domain"
	oauthusecases "github.com/ambi/idmagic/idmagic/oauth2/internal/usecases"
	logoutports "github.com/ambi/idmagic/idmagic/oauth2/logout/ports"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// =====================================================================
// /token (authorization_code grant) → access_token + id_token
// =====================================================================

type ExchangeCodeDeps struct {
	ClientRepo            oauthports.OAuth2ClientRepository
	UserRepo              userports.UserRepository
	RequestStore          oauthports.AuthorizationRequestStore
	CodeStore             oauthports.AuthorizationCodeStore
	McpResourceServerRepo oauthports.McpResourceServerRepository
	// Narrower は、接続先に束縛したコードのクライアントの結び付きを確かめる (REQ-OAUTH2-147)。
	Narrower     ScopeNarrower
	RefreshStore oauthports.RefreshTokenStore
	// AccessTokenDenylist は再提示で最初のアクセストークンを失効させる。nil なら失効させない。
	AccessTokenDenylist oauthports.AccessTokenDenylist
	TokenIssuer         oauthports.TokenIssuer
	ClientSessionStore  logoutports.ClientSessionStore
	Emit                func(spec.DomainEvent)
	// ResolveAttributeDefs は ID Token の属性 claim 生成用。nil 可。
	ResolveAttributeDefs func(ctx context.Context, tenantID string) ([]userdomain.UserAttributeDef, error)
}

type ExchangeCodeInput struct {
	ClientID     string
	Code         string
	CodeVerifier string
	RedirectURI  string
	DpopJKT      string
	MTLSX5TS256  string
	// Resource は RFC 8707 resource indicator。/token へ再指定された場合、
	// /authorize 時に束縛された resource と一致しなければならない (RFC 8707 §2)。
	Resource []string
}

type ExchangeCodeOutput struct {
	AccessToken  string
	IDToken      string
	RefreshToken string
	TokenType    string
	ExpiresIn    int
	Scope        string
}

func ExchangeCodeForToken(ctx context.Context, deps ExchangeCodeDeps, in ExchangeCodeInput) (*ExchangeCodeOutput, error) {
	if in.Code == "" {
		return nil, NewOAuthError("invalid_request", "code is required")
	}
	rec, err := deps.CodeStore.Find(ctx, in.Code)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, NewOAuthError("invalid_grant", "The authorization code is invalid.")
	}
	tenantID := tenantports.TenantID(ctx)
	if rec.TenantID != tenantID {
		return nil, NewOAuthError("invalid_grant", "The authorization code is invalid.")
	}
	now := clock.Now()
	if !now.Before(rec.ExpiresAt) {
		// issued のまま期限切れになったコードが提示されたときだけ expired へ遷移させる
		// (EX-OAUTH2-005-08)。既に redeemed / expired の行は状態がもう変わらない。期限の
		// 後の再提示では失効させない (EX-OAUTH2-005-11)。一度も提示されなかった期限切れ
		// コードはここを通らないので issued のまま残り、housekeeping の DeleteExpiredBatch が
		// cutoff を超えたときに削除する。
		if rec.State == spec.AuthCodeRecordIssued {
			_, _ = deps.CodeStore.MarkExpired(ctx, in.Code)
		}
		return nil, errCodeUsedOrExpired()
	}
	bindingErr := codeBindingError(rec, in)
	if rec.State != spec.AuthCodeRecordIssued {
		// 照合を通った再提示だけを、コードの盗用の兆候として失効させる。照合に失敗した
		// 再提示で失効させると、使用済みのコードを拾った第三者が正当な利用者のトークンを
		// 止められる (OAuth 2.1 §7.5.3)。応答は照合の結果によらず同じにする。
		if bindingErr == nil {
			if err := revokeReplayedGrant(ctx, deps, rec, now, tenantID); err != nil {
				return nil, err
			}
		}
		return nil, errCodeUsedOrExpired()
	}
	if bindingErr != nil {
		if bindingErr.Code == "invalid_target" {
			emit(deps.Emit, &oauthdomain.ResourceAudienceRejected{At: now, TenantID: tenantID, ClientID: in.ClientID, Reason: "invalid_target"})
		}
		return nil, bindingErr
	}

	client, err := deps.ClientRepo.FindByID(ctx, tenantID, in.ClientID)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, NewOAuthError("invalid_client", "unknown client_id")
	}
	if err := checkCIMDScopeCeiling(client, rec.Resource, rec.Scopes); err != nil {
		return nil, err
	}
	user, err := deps.UserRepo.FindBySub(ctx, rec.UserID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return nil, NewOAuthError("invalid_grant", "user is unavailable")
	}
	if user.TenantID != tenantID {
		return nil, NewOAuthError("invalid_grant", "The authorization code is invalid.")
	}
	if !user.IsActive() {
		return nil, NewOAuthError("invalid_grant", "user is disabled")
	}
	var sc *oauthdomain.SenderConstraint
	if in.DpopJKT != "" {
		sc = &oauthdomain.SenderConstraint{Type: spec.SenderConstraintDPoP, JKT: in.DpopJKT}
	} else if in.MTLSX5TS256 != "" {
		sc = &oauthdomain.SenderConstraint{Type: spec.SenderConstraintMTLS, X5TS256: in.MTLSX5TS256}
	}
	resourceServer, err := findBoundResource(ctx, deps.McpResourceServerRepo, tenantID, rec.Resource)
	if err != nil {
		return nil, err
	}
	accessConstraint, bindingErr := ResourceAccessTokenConstraint(resourceServer, client, sc)
	if bindingErr != nil {
		return nil, bindingErr
	}
	// 認可の後に結び付きを外したクライアントへ発行しない。コードを使用済みにする前に確かめる (REQ-OAUTH2-147)。
	if rec.Resource != nil {
		if err := deps.Narrower.RequireBoundClient(ctx, client.ClientID); err != nil {
			if errors.Is(err, oauthusecases.ErrClientNotBound) {
				emit(deps.Emit, &oauthdomain.ResourceAudienceRejected{At: now, TenantID: tenantID, ClientID: in.ClientID, Reason: oauthusecases.ClientNotBoundReason})
			}
			return nil, oauthusecases.BindingOAuthError(err)
		}
	}
	redeemed, err := deps.CodeStore.Redeem(ctx, in.Code, now)
	if err != nil {
		return nil, err
	}
	if redeemed == nil {
		// 照合を通った要求が並行する交換に先を越された。再提示と同じく失効させる。先の
		// 交換が結び付けたトークンを読むため、記録を読み直す。
		if latest, err := deps.CodeStore.Find(ctx, in.Code); err == nil && latest != nil {
			rec = latest
		}
		if err := revokeReplayedGrant(ctx, deps, rec, now, tenantID); err != nil {
			return nil, err
		}
		return nil, NewOAuthError("invalid_grant", "The authorization code was used by a concurrent request.")
	}
	rec = redeemed
	scopes, issueRefresh := oauthdomain.ExchangeScopes(client.GrantTypes, rec.Scopes)

	var audiences []string
	if rec.Resource != nil {
		audiences = []string{*rec.Resource}
	}
	input := oauthports.AccessTokenInput{
		Client:               client,
		Sub:                  user.ID,
		Scopes:               scopes,
		SenderConstraint:     accessConstraint,
		AuthTime:             rec.AuthTime,
		AMR:                  rec.AMR,
		ACR:                  optionalValue(rec.ACR),
		AuthorizationDetails: rec.AuthorizationDetails,
		Audiences:            audiences,
		MaxLifetimeSeconds:   resourceServer.TokenLifetimeSeconds(),
		// 認可コードのスコープは、認証の後、同意の前に割当へ絞ってある (REQ-OAUTH2-124)。
		ScopesNarrowed: true,
	}
	access, jti, err := deps.TokenIssuer.SignAccessToken(ctx, input)
	if err != nil {
		return nil, err
	}
	// 再提示で失効させるため、ID トークンやリフレッシュトークンより先に結び付ける。
	if err := deps.CodeStore.LinkAccessToken(ctx, rec.Code, jti); err != nil {
		return nil, err
	}
	emit(deps.Emit, &oauthdomain.AccessTokenIssued{At: now, TenantID: tenantID, JTI: jti, ClientID: client.ClientID, UserID: user.ID, Scopes: scopes, SenderConstraint: senderConstraintTag(accessConstraint)})
	emit(deps.Emit, &oauthdomain.AuthorizationCodeRedeemed{At: now, TenantID: tenantID, ClientID: client.ClientID, UserID: user.ID})
	if rec.Resource != nil {
		emit(deps.Emit, &oauthdomain.ResourceScopedTokenIssued{At: now, TenantID: tenantID, ClientID: client.ClientID, Resource: *rec.Resource, Scopes: scopes})
	}

	var idToken string
	if slices.Contains(scopes, "openid") {
		idToken, err = deps.TokenIssuer.SignIDToken(ctx, oauthports.IDTokenInput{
			Client:    client,
			User:      user,
			Scopes:    scopes,
			Nonce:     rec.Nonce,
			AuthTime:  rec.AuthTime,
			AMR:       rec.AMR,
			ACR:       optionalValue(rec.ACR),
			Sid:       optionalValue(rec.Sid),
			AtHashFor: access,

			ResolveAttributeDefs: deps.ResolveAttributeDefs,
		})
		if err != nil {
			return nil, err
		}
	}

	var refreshToken string
	if deps.RefreshStore != nil && issueRefresh {
		gen, err := oauthdomain.GenerateInitialRefreshToken(client.ClientID, user.ID, scopes, sc, rec.Sid, rec.Resource, now, entropy.Crypto())
		if err != nil {
			return nil, err
		}
		gen.Record.TenantID = tenantID
		authTime := rec.AuthTime
		gen.Record.AuthTime, gen.Record.AMR, gen.Record.ACR = &authTime, slices.Clone(rec.AMR), rec.ACR
		if err := deps.RefreshStore.Create(ctx, gen.Record); err != nil {
			return nil, err
		}
		emit(deps.Emit, &oauthdomain.RefreshTokenIssued{At: now, TenantID: tenantID, TokenID: gen.Record.ID, FamilyID: gen.Record.FamilyID, ClientID: client.ClientID, UserID: user.ID})
		if err := deps.CodeStore.LinkFamily(ctx, rec.Code, gen.Record.FamilyID); err != nil {
			return nil, err
		}
		refreshToken = gen.Token
	}

	if deps.RequestStore != nil {
		_ = deps.RequestStore.UpdateState(ctx, rec.AuthorizationRequestID, spec.AuthFlowExchanged)
	}
	if deps.ClientSessionStore != nil && rec.Sid != nil && *rec.Sid != "" {
		if err := deps.ClientSessionStore.Upsert(ctx, &logoutdomain.ClientSession{
			TenantID: tenantID, Sid: *rec.Sid, ClientID: client.ClientID,
			FirstIssuedAt: now, LastIssuedAt: now,
		}); err != nil {
			return nil, err
		}
	}

	tokenType := oauthdomain.PresentationTokenType(accessConstraint)
	return &ExchangeCodeOutput{
		AccessToken:  access,
		IDToken:      idToken,
		RefreshToken: refreshToken,
		TokenType:    tokenType,
		ExpiresIn:    input.LifetimeSeconds(deps.TokenIssuer.AccessTokenTTLSeconds()),
		Scope:        strings.Join(scopes, " "),
	}, nil
}

// checkCIMDScopeCeiling は、CIMD のクライアントの現在の文書が、要求のスコープを今も登録しているかを確かめる。
// resource を持つ付与のスコープは接続先のもので、割当が上限を決めるので比べない (REQ-OAUTH2-124)。
func checkCIMDScopeCeiling(client *oauthdomain.OAuth2Client, resource *string, scopes []string) error {
	if client.MetadataDocument && oauthusecases.ExceedsClientScopes(client, resource != nil, scopes) {
		return NewOAuthError("invalid_scope", "The requested scope exceeds the client scope allowance.")
	}
	return nil
}

func optionalValue(value *string) string {
	if value == nil {
		return ""
	}
	return *value
}

func errCodeUsedOrExpired() *OAuthError {
	return NewOAuthError("invalid_grant", "The authorization code has been used or has expired.")
}

// codeBindingError は交換の要求がコードに束縛されたクライアント、redirect_uri、PKCE、
// resource と一致するかを判定し、一致しなければ返すべき拒否を返す。
func codeBindingError(rec *oauthdomain.AuthorizationCodeRecord, in ExchangeCodeInput) *OAuthError {
	if rec.ClientID != in.ClientID {
		return NewOAuthError("invalid_grant", "The authorization code is not bound to the client.")
	}
	// RFC 6749 4.1.3: 認可リクエストで示した redirect_uri は再送を必須にする。省いた
	// 認可リクエストのコードだけ省いた交換を受け入れ、送られた値は配送先と照合する。
	if in.RedirectURI == "" {
		if !rec.RedirectURIOmitted {
			return NewOAuthError("invalid_request", "redirect_uri is required because the authorization request included it")
		}
	} else if rec.RedirectURI != in.RedirectURI {
		return NewOAuthError("invalid_grant", "The redirect_uri does not match.")
	}
	if rec.CodeChallenge != "" && in.CodeVerifier == "" {
		return NewOAuthError("invalid_request", "code_verifier is required")
	}
	if rec.CodeChallenge == "" && in.CodeVerifier != "" {
		return NewOAuthError("invalid_grant", "code_verifier was not bound to the authorization code")
	}
	if rec.CodeChallenge != "" && !oauthdomain.VerifyPKCES256(in.CodeVerifier, rec.CodeChallenge) {
		return NewOAuthError("invalid_grant", "PKCE verification failed")
	}
	// RFC 8707 §2 — /token に resource が再指定された場合、/authorize 時に束縛された
	// resource と一致しなければならない。新規 resource の後付け指定は拒否する。
	if requested := nonEmpty(in.Resource); len(requested) > 0 {
		if len(requested) > 1 || rec.Resource == nil || requested[0] != *rec.Resource {
			return NewOAuthError("invalid_target", "token request resource does not match authorization request")
		}
	}
	return nil
}

// revokeReplayedGrant は、期限内の使用済みの認可コードが照合を通る要求で再び提示された
// ときに、最初の交換で発行したアクセストークンと発行ファミリーを失効させ、検出を通知する
// (RFC 6749 §4.1.2、REQ-OAUTH2-005)。
//
// アクセストークンの失効の一覧の期限は、失効させる時刻に寿命を足した時刻にする。最初の
// アクセストークンは今より前に発行しているので、その exp より後になる。一覧への登録の
// 失敗は返す。失効したと思わせて有効なトークンを残さないためである。
//
// ファミリーの通知は refresh トークンの再利用検出と同じ意味を持つので、失効と TokenRevoked の
// 組み立ては revokeFamilyAndNotify (refresh_tokens.go) を共有する。RefreshTokenReuseDetected
// はこの経路固有の検出通知としてここで発行する。
func revokeReplayedGrant(
	ctx context.Context, deps ExchangeCodeDeps, rec *oauthdomain.AuthorizationCodeRecord,
	now time.Time, tenantID string,
) error {
	if rec.IssuedAccessJTI != nil && deps.AccessTokenDenylist != nil {
		expiresAt := now.Add(time.Duration(deps.TokenIssuer.AccessTokenTTLSeconds()) * time.Second)
		if err := deps.AccessTokenDenylist.Add(ctx, *rec.IssuedAccessJTI, expiresAt); err != nil {
			return err
		}
		emit(deps.Emit, &oauthdomain.TokenRevoked{
			At: now, TenantID: tenantID, TokenType: "access_token", TokenID: *rec.IssuedAccessJTI, Reason: "reuse_detected",
		})
	}
	if rec.IssuedFamilyID == nil || deps.RefreshStore == nil {
		return nil
	}
	revokeFamilyAndNotify(ctx, deps.RefreshStore, deps.Emit, *rec.IssuedFamilyID, tenantID, now)
	emit(deps.Emit, &oauthdomain.RefreshTokenReuseDetected{
		At: now, TenantID: tenantID, FamilyID: *rec.IssuedFamilyID, ClientID: rec.ClientID, UserID: rec.UserID,
	})
	return nil
}
