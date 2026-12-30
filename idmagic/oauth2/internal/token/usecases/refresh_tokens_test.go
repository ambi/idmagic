package usecases

// 主要ユースケース追跡: REQ-OAUTH2-006。

// SCL シナリオ "absolute_expires_at を超えた refresh token はローテーション不可" と
// sender constraint 不一致 (DPoP / mTLS) で invalid_grant になることを担保する。

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"

	"github.com/ambi/idmagic/idmagic/shared/security/entropy"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type refreshFixture struct {
	deps   RefreshDeps
	token  string
	record *oauthdomain.RefreshTokenRecord
}

func newRefreshFixture(t *testing.T, sc *oauthdomain.SenderConstraint, now time.Time, ttl time.Duration) refreshFixture {
	t.Helper()
	clientRepo := pgstore.NewClientRepository(t)
	userRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	refreshStore := pgstore.NewRefreshTokenStore(t)
	issuer := &fakeTokenIssuer{}

	clientRepo.Seed(&oauthdomain.OAuth2Client{
		ClientID: "client", ClientType: spec.ClientConfidential,
		RedirectURIs:             []string{"https://client.example/cb"},
		GrantTypes:               []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		Scope:                    "openid offline_access",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
	})
	if err := testing_put.User(context.Background(), userRepo, &userdomain.User{
		TenantID: pgstore.DefaultTenant, ID: pgstore.ID("user"), PreferredUsername: "alice", PasswordHash: "hash",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	gen, err := oauthdomain.GenerateInitialRefreshToken("client", pgstore.ID("user"), []string{"openid", "offline_access"}, sc, nil, nil, now, entropy.Crypto())
	if err != nil {
		t.Fatal(err)
	}
	// 期限を上書きして AbsoluteExpiresAt の境界を意図した値に揃える。
	gen.Record.AbsoluteExpiresAt = now.Add(ttl)
	gen.Record.TenantID = pgstore.DefaultTenant
	if err := refreshStore.Create(testing_tenant.Default(context.Background()), gen.Record); err != nil {
		t.Fatal(err)
	}

	return refreshFixture{
		deps: RefreshDeps{
			ClientRepo: clientRepo, UserRepo: userRepo,
			RefreshStore: refreshStore, TokenIssuer: issuer,
		},
		token:  gen.Token,
		record: gen.Record,
	}
}

func TestRefreshTokensRejectsAbsoluteTTLExpired(t *testing.T) {
	now := time.Now().UTC()
	// AbsoluteExpiresAt を過去にしてローテーション不可を観測する。
	f := newRefreshFixture(t, nil, now, -time.Minute)
	_, err := RefreshTokens(testing_tenant.Default(context.Background()), f.deps, RefreshInput{
		ClientID: "client", RefreshToken: f.token,
	}, now)
	if err == nil {
		t.Fatal("expected absolute_expires_at rejection")
	}
	var oe *OAuthError
	if !errors.As(err, &oe) || oe.Code != "invalid_grant" {
		t.Fatalf("expected invalid_grant, got %v", err)
	}
}

func TestRefreshTokensRejectsDPoPSenderConstraintMismatch(t *testing.T) {
	now := time.Now().UTC()
	sc := &oauthdomain.SenderConstraint{Type: spec.SenderConstraintDPoP, JKT: "expected-jkt"}
	f := newRefreshFixture(t, sc, now, time.Hour)
	_, err := RefreshTokens(testing_tenant.Default(context.Background()), f.deps, RefreshInput{
		ClientID:     "client",
		RefreshToken: f.token,
		ProofJKT:     "different-jkt",
	}, now)
	if err == nil {
		t.Fatal("expected DPoP sender constraint rejection")
	}
	var oe *OAuthError
	if !errors.As(err, &oe) || oe.Code != "invalid_grant" {
		t.Fatalf("expected invalid_grant, got %v", err)
	}
}

func TestRefreshTokensRejectsMTLSSenderConstraintMismatch(t *testing.T) {
	now := time.Now().UTC()
	sc := &oauthdomain.SenderConstraint{Type: spec.SenderConstraintMTLS, X5TS256: "expected-thumbprint"}
	f := newRefreshFixture(t, sc, now, time.Hour)
	_, err := RefreshTokens(testing_tenant.Default(context.Background()), f.deps, RefreshInput{
		ClientID:     "client",
		RefreshToken: f.token,
		ProofX5TS256: "attacker-thumbprint",
	}, now)
	if err == nil {
		t.Fatal("expected mTLS sender constraint rejection")
	}
	var oe *OAuthError
	if !errors.As(err, &oe) || oe.Code != "invalid_grant" {
		t.Fatalf("expected invalid_grant, got %v", err)
	}
}

func TestRefreshTokensAcceptsMatchingDPoPProof(t *testing.T) {
	now := time.Now().UTC()
	sc := &oauthdomain.SenderConstraint{Type: spec.SenderConstraintDPoP, JKT: "matching-jkt"}
	f := newRefreshFixture(t, sc, now, time.Hour)
	// tenant context が無いと FindByID は default を期待するが、Seed では明示せず
	// pgstore.OAuth2ClientRepository が空 tenant_id でマッチするため通る。
	ctx := tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: f.record.TenantID, Status: tenancydomain.TenantStatusActive}, "", "")
	res, err := RefreshTokens(
		ctx,
		f.deps,
		RefreshInput{ClientID: "client", RefreshToken: f.token, ProofJKT: "matching-jkt"},
		now,
	)
	if err != nil {
		t.Fatalf("matching proof rejected: %v", err)
	}
	if res.AccessToken == "" || res.RefreshToken == "" {
		t.Fatalf("expected rotated tokens, got %+v", res)
	}
	// ローテーション後は旧 refresh token が使えない。使えたままなら、盗まれた
	// token をいつまでも使い回せる。
	if _, err := RefreshTokens(
		ctx,
		f.deps,
		RefreshInput{ClientID: "client", RefreshToken: f.token, ProofJKT: "matching-jkt"},
		now,
	); err == nil {
		t.Fatal("replaying the rotated refresh token must be rejected")
	}
}

// refresh トークンの再利用は invalid_grant で拒否され、発行ファミリーの token がすべて
// 失効し、失効した token ごとに TokenRevoked が発行される。RefreshTokenReuseDetected
// (検出の通知) と TokenRevoked (失効した token の記録) の両方が揃うことを読む。
//
//spec:covers EX-OAUTH2-006-02: ローテーション済みの旧リフレッシュトークンを再使用すると invalid_grant で拒否され、記録が Revoked になり family も失効し、RefreshTokenReuseDetected と TokenRevoked が発行される。
func TestRefreshTokensReuseRevokesFamilyAndNotifiesTokenRevoked(t *testing.T) {
	now := time.Now().UTC()
	f := newRefreshFixture(t, nil, now, time.Hour)
	var events []spec.DomainEvent
	f.deps.Emit = func(e spec.DomainEvent) { events = append(events, e) }
	ctx := tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: f.record.TenantID, Status: tenancydomain.TenantStatusActive}, "", "")

	if _, err := RefreshTokens(ctx, f.deps, RefreshInput{ClientID: "client", RefreshToken: f.token}, now); err != nil {
		t.Fatalf("ローテーションに失敗: %v", err)
	}
	events = nil
	if _, err := RefreshTokens(ctx, f.deps, RefreshInput{ClientID: "client", RefreshToken: f.token}, now); err == nil {
		t.Fatal("使用済みリフレッシュトークンの再提示が拒否されない")
	}
	types := make([]string, 0, len(events))
	for _, e := range events {
		types = append(types, e.EventType())
	}
	if !slices.Contains(types, "RefreshTokenReuseDetected") {
		t.Fatalf("再利用の検出で RefreshTokenReuseDetected が発行されていない: %v", types)
	}
	if !slices.Contains(types, "TokenRevoked") {
		t.Fatalf("再利用の検出で TokenRevoked が発行されていない: %v", types)
	}
}

// OpenID の適合試験 oidcc-refresh-token が確かめる、リフレッシュトークンとクライアントの結び付き。
// RFC 6749 §6 は、リフレッシュトークンが認証したクライアントに発行されたものであることの検証を求める。
// 別のクライアントが提示したトークンでは、新しいトークンを発行しない。
func TestRefreshTokensRejectsATokenPresentedByAnotherClient(t *testing.T) {
	now := time.Now().UTC()
	f := newRefreshFixture(t, nil, now, time.Hour)
	ctx := testing_tenant.Default(context.Background())
	if err := testing_oauth2.PutClient(ctx, f.deps.ClientRepo, &oauthdomain.OAuth2Client{
		TenantID: f.record.TenantID, ClientID: "other-client", ClientType: spec.ClientConfidential,
		RedirectURIs:             []string{"https://other.example/cb"},
		GrantTypes:               []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken},
		ResponseTypes:            []spec.ResponseType{spec.ResponseTypeCode},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		Scope:                    "openid offline_access",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
		UpdatedAt:                now,
	}); err != nil {
		t.Fatal(err)
	}

	result, err := RefreshTokens(ctx, f.deps, RefreshInput{
		ClientID: "other-client", RefreshToken: f.token,
	}, now)
	var oe *OAuthError
	if !errors.As(err, &oe) || oe.Code != "invalid_grant" {
		t.Fatalf("expected invalid_grant for another client's refresh token, got result=%v err=%v", result, err)
	}
	if result != nil {
		t.Fatalf("tokens were issued to another client: %v", result)
	}
}
