// リフレッシュトークンによる再発行。ローテーション + ファミリー失効。
package usecases

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/security/entropy"

	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	ssports "github.com/ambi/idmagic/idmagic/sharedsignals/ports"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type RefreshInput struct {
	ClientID     string
	RefreshToken string
	Scope        string
	Resource     []string
	ProofJKT     string
	ProofX5TS256 string
}

type RefreshResult struct {
	AccessToken  string
	RefreshToken string
	TokenType    string
	ExpiresIn    int
	Scope        string
}

type RefreshDeps struct {
	ClientRepo            oauthports.OAuth2ClientRepository
	UserRepo              userports.UserRepository
	RefreshStore          oauthports.RefreshTokenStore
	McpResourceServerRepo oauthports.McpResourceServerRepository
	// UserEpochs は User の失効エポックより前の発行を拒む (REQ-SHAREDSIGNALS-012)。nil なら判定しない。
	UserEpochs ssports.UserRevocationEpochRepository
	// Applications は、クライアントの Application が無効か利用者の割り当てがないリフレッシュを拒む
	// (REQ-OAUTH2-116)。nil なら判定しない。
	Applications ApplicationUse
	// Delegation は、Agent に束縛したクライアントのリフレッシュを MCP サーバーの割当で確かめる (REQ-OAUTH2-122)。
	Delegation  AgentDelegation
	TokenIssuer oauthports.TokenIssuer
	Authorizer  accessports.Authorizer
	// Narrower は接続先のスコープをその時点の割当で絞り直す (REQ-OAUTH2-125)。
	Narrower ScopeNarrower
	Emit     func(spec.DomainEvent)
}

func RefreshTokens(ctx context.Context, deps RefreshDeps, in RefreshInput, now time.Time) (*RefreshResult, error) {
	if now.IsZero() {
		now = clock.Now()
	}
	tenantID := tenantports.TenantID(ctx)
	client, err := deps.ClientRepo.FindByID(ctx, tenantID, in.ClientID)
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, NewOAuthError("invalid_client", "Client authentication failed.")
	}
	hash := oauthdomain.HashRefreshToken(in.RefreshToken)
	record, err := deps.RefreshStore.FindByHash(ctx, hash)
	if err != nil {
		return nil, err
	}
	if record == nil {
		return nil, NewOAuthError("invalid_grant", "The refresh token is invalid.")
	}
	if record.TenantID != tenantID {
		return nil, NewOAuthError("invalid_grant", "The refresh token is invalid.")
	}
	if record.ClientID != client.ClientID {
		_, _ = deps.RefreshStore.RevokeFamily(ctx, record.FamilyID)
		emit(deps.Emit, &oauthdomain.RefreshTokenReuseDetected{At: now, TenantID: tenantID, FamilyID: record.FamilyID, TokenID: record.ID, ClientID: client.ClientID, UserID: record.UserID})
		return nil, NewOAuthError("invalid_grant", "The refresh token owner does not match.")
	}
	if oauthdomain.IsRefreshTokenReplay(record) {
		revokeFamilyAndNotify(ctx, deps.RefreshStore, deps.Emit, record.FamilyID, tenantID, now)
		emit(deps.Emit, &oauthdomain.RefreshTokenReuseDetected{At: now, TenantID: tenantID, FamilyID: record.FamilyID, TokenID: record.ID, ClientID: client.ClientID, UserID: record.UserID})
		return nil, NewOAuthError("invalid_grant", "The refresh token has already been used.")
	}
	if oauthdomain.IsRefreshTokenAbsoluteExpired(record, now) {
		return nil, NewOAuthError("invalid_grant", "The refresh token has exceeded its absolute lifetime.")
	}
	user, err := deps.UserRepo.FindBySub(ctx, record.UserID)
	if err != nil {
		return nil, err
	}
	if user == nil {
		_, _ = deps.RefreshStore.RevokeFamily(ctx, record.FamilyID)
		return nil, NewOAuthError("invalid_grant", "user is unavailable")
	}
	if user.TenantID != tenantID {
		return nil, NewOAuthError("invalid_grant", "The refresh token is invalid.")
	}
	if !user.IsActive() {
		_, _ = deps.RefreshStore.RevokeFamily(ctx, record.FamilyID)
		return nil, NewOAuthError("invalid_grant", "user is disabled")
	}
	if deps.UserEpochs != nil {
		epoch, err := deps.UserEpochs.FindByUser(ctx, tenantID, record.UserID)
		if err != nil {
			return nil, err
		}
		if epoch != nil && epoch.Supersedes(record.IssuedAt) {
			_, _ = deps.RefreshStore.RevokeFamily(ctx, record.FamilyID)
			return nil, NewOAuthError("invalid_grant", "The refresh token was revoked.")
		}
	}
	// 停止と解除はファミリーを失効させない。再び有効にしたときに同じトークンを通すためである。
	withdrawn, err := refreshApplicationWithdrawn(ctx, deps.Applications, deps.Delegation, tenantID, client, record.UserID, optionalResource(record.Resource))
	if err != nil {
		return nil, err
	}
	if withdrawn {
		return nil, NewOAuthError("invalid_grant", "The user is not allowed to access this application.")
	}

	d, err := evaluateRefreshPolicy(ctx, deps.Authorizer, client, record, in, now)
	if err != nil {
		return nil, err
	}
	if !d.Permit {
		return nil, NewOAuthError("invalid_grant", "Refresh was rejected: "+strings.Join(d.Reasons, ", "))
	}

	scopes := record.Scopes
	if requested := strings.Fields(in.Scope); len(requested) > 0 {
		for _, scope := range requested {
			if !slices.Contains(record.Scopes, scope) {
				return nil, NewOAuthError("invalid_scope", "The requested scope exceeds the original grant.")
			}
		}
		scopes = requested
	}
	if err := checkCIMDScopeCeiling(client, record.Resource, scopes); err != nil {
		return nil, err
	}
	resourceServer, err := validateRefreshResource(ctx, deps.McpResourceServerRepo, tenantID, in.Resource, record.Resource, scopes)
	if err != nil {
		if oe, ok := errors.AsType[*OAuthError](err); ok && oe.Code == "invalid_target" {
			emit(deps.Emit, &oauthdomain.ResourceAudienceRejected{At: now, TenantID: tenantID, ClientID: client.ClientID, Reason: "invalid_target"})
		}
		return nil, err
	}
	constraint := record.SenderConstraint
	if resourceServer != nil && constraint == nil {
		if in.ProofJKT != "" {
			constraint = &oauthdomain.SenderConstraint{Type: spec.SenderConstraintDPoP, JKT: in.ProofJKT}
		} else if in.ProofX5TS256 != "" {
			constraint = &oauthdomain.SenderConstraint{Type: spec.SenderConstraintMTLS, X5TS256: in.ProofX5TS256}
		}
	}
	accessConstraint, bindingErr := ResourceAccessTokenConstraint(resourceServer, client, constraint)
	if bindingErr != nil {
		return nil, bindingErr
	}
	var audiences []string
	if record.Resource != nil {
		audiences = []string{*record.Resource}
	}

	// 接続先のスコープは元の付与を上限に、その時点の割当で絞り直す (REQ-OAUTH2-125)。ローテーションの前に絞り、
	// 何も残らないか割当を読めない更新でリフレッシュトークンを消費しない。
	narrowed := oauthports.AccessTokenInput{Client: client, Sub: record.UserID, Scopes: scopes, Audiences: audiences}
	if err := deps.Narrower.NarrowIssuance(ctx, &narrowed, "invalid_grant"); err != nil {
		return nil, err
	}
	scopes = narrowed.Scopes

	// ローテーションの確定後に拒否すると、再試行が再利用と判定されファミリーごと失効する (REQ-OAUTH2-075)。
	if guard, ok := deps.TokenIssuer.(oauthports.IssuanceGuard); ok {
		if err := guard.Precheck(ctx, oauthports.AccessTokenInput{Client: client, Sub: record.UserID, Scopes: scopes, Audiences: audiences, ScopesNarrowed: true}); err != nil {
			return nil, err
		}
	}

	newTok, err := oauthdomain.RotateRefreshToken(record, now, entropy.Crypto())
	if err != nil {
		return nil, err
	}
	newTok.Record.SenderConstraint = constraint
	rotated, err := deps.RefreshStore.Rotate(ctx, record.ID, newTok.Record)
	if err != nil {
		return nil, err
	}
	if rotated == nil {
		_, _ = deps.RefreshStore.RevokeFamily(ctx, record.FamilyID)
		return nil, NewOAuthError("invalid_grant", "The refresh token was invalidated by a concurrent refresh.")
	}
	emit(deps.Emit, &oauthdomain.RefreshTokenRotated{At: now, TenantID: tenantID, OldTokenID: record.ID, NewTokenID: newTok.Record.ID, FamilyID: record.FamilyID})

	// RFC 6749 §6: アクセストークンだけを絞り、次のリフレッシュトークンには元の付与を残す。
	// リフレッシュは利用者の認証ではないので、認証の時刻と方式は元の付与のものを載せる
	// (RFC 9068 §2.2.1)。記録のない付与では載せない。
	authTime, acr := int64(0), ""
	if record.AuthTime != nil {
		authTime = *record.AuthTime
	}
	if record.ACR != nil {
		acr = *record.ACR
	}
	input := oauthports.AccessTokenInput{
		Client:             client,
		Sub:                record.UserID,
		Scopes:             scopes,
		SenderConstraint:   accessConstraint,
		AuthTime:           authTime,
		AMR:                record.AMR,
		ACR:                acr,
		Audiences:          audiences,
		MaxLifetimeSeconds: resourceServer.TokenLifetimeSeconds(),

		ScopesNarrowed: true,
	}
	access, jti, err := deps.TokenIssuer.SignAccessToken(ctx, input)
	if err != nil {
		return nil, err
	}
	emit(deps.Emit, &oauthdomain.AccessTokenIssued{At: now, TenantID: tenantID, JTI: jti, ClientID: client.ClientID, UserID: record.UserID, Scopes: scopes, SenderConstraint: senderConstraintTag(accessConstraint)})
	if newTok.Record.Resource != nil {
		emit(deps.Emit, &oauthdomain.ResourceScopedTokenIssued{At: now, TenantID: tenantID, ClientID: client.ClientID, Resource: *newTok.Record.Resource, Scopes: scopes})
	}

	tokenType := oauthdomain.PresentationTokenType(accessConstraint)
	return &RefreshResult{
		AccessToken:  access,
		RefreshToken: newTok.Token,
		TokenType:    tokenType,
		ExpiresIn:    input.LifetimeSeconds(deps.TokenIssuer.AccessTokenTTLSeconds()),
		Scope:        strings.Join(scopes, " "),
	}, nil
}

func validateRefreshResource(ctx context.Context, repo oauthports.McpResourceServerRepository, tenantID string, requested []string, bound *string, scopes []string) (*oauthdomain.McpResourceServer, error) {
	if len(requested) > 1 {
		return nil, NewOAuthError("invalid_target", "only one resource can be specified (1 token = 1 resource)")
	}
	if len(requested) == 0 || requested[0] == "" {
		return findBoundResource(ctx, repo, tenantID, bound)
	}
	if bound == nil || requested[0] != *bound {
		return nil, NewOAuthError("invalid_target", "The requested resource does not match the original grant.")
	}
	return ResolveResourceIndicator(ctx, repo, tenantID, requested, scopes)
}

// findBoundResource は元の付与の宛先の現在の設定を読む。省略時の宛先は元の付与が決めるため、
// 登録の停止や削除によって束縛を変えない (RFC8707-REFRESH-RESOURCE)。
func findBoundResource(ctx context.Context, repo oauthports.McpResourceServerRepository, tenantID string, bound *string) (*oauthdomain.McpResourceServer, error) {
	if bound == nil {
		return nil, nil //nolint:nilnil // 接続先を持たない付与
	}
	if repo == nil {
		return nil, NewOAuthError("temporarily_unavailable", "Resource settings are unavailable.")
	}
	return repo.FindByResource(ctx, tenantID, *bound)
}

func evaluateRefreshPolicy(
	ctx context.Context,
	authorizer accessports.Authorizer,
	client *oauthdomain.OAuth2Client,
	record *oauthdomain.RefreshTokenRecord,
	in RefreshInput,
	now time.Time,
) (spec.AuthZResponse, error) {
	props := spec.AuthZResourceProps{
		Revoked:           record.Revoked,
		Rotated:           record.Rotated,
		AbsoluteExpiresAt: record.AbsoluteExpiresAt,
		SenderConstraint:  authZSenderConstraint(record.SenderConstraint),
	}
	var pop *spec.AuthZProofOfPossession
	if record.SenderConstraint != nil {
		valid := false
		switch record.SenderConstraint.Type {
		case spec.SenderConstraintDPoP:
			valid = record.SenderConstraint.JKT == in.ProofJKT
		case spec.SenderConstraintMTLS:
			valid = record.SenderConstraint.X5TS256 == in.ProofX5TS256
		}
		pop = &spec.AuthZProofOfPossession{Valid: valid}
	}
	req := spec.AuthZRequest{
		Subject:  spec.AuthZSubject{Type: "Client", ID: client.ClientID, Properties: spec.AuthZSubjectProps{GrantTypes: client.GrantTypes}},
		Action:   spec.ActionTokenGrantRefresh,
		Resource: spec.AuthZResource{Type: "RefreshToken", Properties: props},
		Context:  spec.AuthZContext{ProofOfPossession: pop, Now: now},
	}
	if authorizer == nil {
		return spec.Evaluate(req), nil
	}
	return authorizer.Authorize(ctx, req)
}

// revokeFamilyAndNotify は再利用検出で発行ファミリーを失効させ、実際に Revoked へ
// 遷移した token ごとに TokenRevoked を発行する (RFC 9700 §4.10)。認可コード再提示
// (exchange_code.go の revokeReplayedGrant) と refresh トークン再利用 (このファイル) は
// 同じ状況を表すので、通知の組み立てを 1 か所にまとめて両者が同じ形で黙らないようにする。
func revokeFamilyAndNotify(ctx context.Context, store oauthports.RefreshTokenStore, emitFn func(spec.DomainEvent), familyID, tenantID string, now time.Time) {
	if store == nil {
		return
	}
	revokedIDs, _ := store.RevokeFamily(ctx, familyID)
	for _, tokenID := range revokedIDs {
		emit(emitFn, &oauthdomain.TokenRevoked{At: now, TenantID: tenantID, TokenType: "refresh_token", TokenID: tokenID, Reason: "reuse_detected"})
	}
}

func authZSenderConstraint(sc *oauthdomain.SenderConstraint) *spec.AuthZSenderConstraint {
	if sc == nil {
		return nil
	}
	return &spec.AuthZSenderConstraint{Type: sc.Type}
}
