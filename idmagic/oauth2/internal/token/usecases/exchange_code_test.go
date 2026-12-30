package usecases

// 主要ユースケース追跡: REQ-OAUTH2-005。

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/oauth2/testing_oauth2"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

type fakeTokenIssuer struct {
	idTokenCalls         int
	lastIDTokenInput     oauthports.IDTokenInput
	lastAccessTokenInput oauthports.AccessTokenInput
}

func (f *fakeTokenIssuer) SignAccessToken(_ context.Context, in oauthports.AccessTokenInput) (string, string, error) {
	f.lastAccessTokenInput = in
	return "access-token", "jti-1", nil
}

func (f *fakeTokenIssuer) SignIDToken(_ context.Context, in oauthports.IDTokenInput) (string, error) {
	f.idTokenCalls++
	f.lastIDTokenInput = in
	return "id-token", nil
}

func (f *fakeTokenIssuer) AccessTokenTTLSeconds() int { return 600 }
func (f *fakeTokenIssuer) IDTokenTTLSeconds() int     { return 3600 }

type exchangeFixture struct {
	deps         ExchangeCodeDeps
	codeStore    *pgstore.AuthorizationCodeStore
	refreshStore *pgstore.RefreshTokenStore
	denylist     *pgstore.AccessTokenDenylist
	code         *oauthdomain.AuthorizationCodeRecord
	issuer       *fakeTokenIssuer
	events       *[]spec.DomainEvent
}

// replaceCode は、fixture が置いた認可コードを code に置き換える。製品には、発行済みのコードを置き換える操作がない。
func (f exchangeFixture) replaceCode(ctx context.Context, code *oauthdomain.AuthorizationCodeRecord) error {
	return testing_oauth2.ReplaceCode(ctx, f.codeStore.Pool, f.codeStore, code)
}

func newExchangeFixture(t *testing.T, scopes []string) exchangeFixture {
	t.Helper()
	clientRepo := pgstore.NewClientRepository(t)
	userRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	codeStore := pgstore.NewAuthorizationCodeStore(t)
	refreshStore := pgstore.NewRefreshTokenStore(t)
	issuer := &fakeTokenIssuer{}

	now := time.Now().UTC()
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		ClientID: "client", ClientType: spec.ClientConfidential,
		RedirectURIs: []string{"https://client.example/cb"},
		GrantTypes:   []spec.GrantType{spec.GrantAuthorizationCode, spec.GrantRefreshToken},
		ResponseTypes: []spec.ResponseType{
			spec.ResponseTypeCode,
		},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodClientSecretBasic,
		Scope:                    "openid profile offline_access",
		IDTokenSignedResponseAlg: signingdomain.SigAlgPS256,
		FapiProfile:              oauthdomain.FapiNone,
		CreatedAt:                now,
	})
	if err := testing_put.User(testing_tenant.Default(context.Background()), userRepo, &userdomain.User{
		TenantID: pgstore.DefaultTenant, ID: pgstore.ID("user"), PreferredUsername: "alice", PasswordHash: "hash",
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	verifier := "verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	sum := sha256.Sum256([]byte(verifier))
	code := &oauthdomain.AuthorizationCodeRecord{
		Code:                   "authorization-code",
		AuthorizationRequestID: "00000000-0000-4000-8000-000000000001",
		ClientID:               "client",
		UserID:                 pgstore.ID("user"),
		Scopes:                 scopes,
		RedirectURI:            "https://client.example/cb",
		CodeChallenge:          base64.RawURLEncoding.EncodeToString(sum[:]),
		CodeChallengeMethod:    spec.CodeChallengeMethodS256,
		AuthTime:               now.Unix(),
		State:                  spec.AuthCodeRecordIssued,
		IssuedAt:               now,
		ExpiresAt:              now.Add(time.Minute),
	}
	if err := codeStore.Create(testing_tenant.Default(context.Background()), code); err != nil {
		t.Fatal(err)
	}
	// 具体例が `Then` にイベントの発行を並べているので、fixture は発行されたイベントを
	// 保持する。応答だけを読むと、失効の記録は残しつつ通知を出さない実装を見分けられない。
	events := &[]spec.DomainEvent{}
	denylist := pgstore.NewAccessTokenDenylist(t)
	servers := pgstore.NewMcpResourceServerRepository(t)
	servers.Seed(&oauthdomain.McpResourceServer{ID: pgstore.ID("tools"), Resource: "https://mcp.example.com/tools", State: oauthdomain.McpResourceServerActive, DPoPRequired: new(false)})
	return exchangeFixture{
		deps: ExchangeCodeDeps{
			ClientRepo: clientRepo, UserRepo: userRepo, CodeStore: codeStore,
			RefreshStore: refreshStore, AccessTokenDenylist: denylist, TokenIssuer: issuer,
			McpResourceServerRepo: servers, Narrower: narrowerFor(servers),
			Emit: func(event spec.DomainEvent) { *events = append(*events, event) },
		},
		codeStore: codeStore, refreshStore: refreshStore, denylist: denylist, code: code, issuer: issuer,
		events: events,
	}
}

// emitted は発行されたイベント型の一覧を返す。
func (f exchangeFixture) emitted() []string {
	types := make([]string, 0, len(*f.events))
	for _, event := range *f.events {
		types = append(types, event.EventType())
	}
	return types
}

func exchangeInput(verifier string) ExchangeCodeInput {
	return ExchangeCodeInput{
		ClientID: "client", Code: "authorization-code",
		CodeVerifier: verifier, RedirectURI: "https://client.example/cb",
	}
}

//spec:covers REQ-OAUTH2-005: PKCE を省いて発行した confidential のコードは verifier なしで交換できる。
func TestExchangeCodeWithoutPKCE(t *testing.T) {
	f := newExchangeFixture(t, []string{"openid"})
	f.code.CodeChallenge = ""
	f.code.CodeChallengeMethod = ""
	ctx := testing_tenant.Default(t.Context())
	if err := f.replaceCode(ctx, f.code); err != nil {
		t.Fatal(err)
	}
	out, err := ExchangeCodeForToken(ctx, f.deps, exchangeInput(""))
	if err != nil || out == nil || out.AccessToken == "" || out.IDToken == "" {
		t.Fatalf("exchange without PKCE=%+v err=%v", out, err)
	}
	stored, err := f.codeStore.Find(ctx, f.code.Code)
	if err != nil || stored.State != spec.AuthCodeRecordRedeemed {
		t.Fatalf("redeemed code=%+v err=%v", stored, err)
	}
}

//spec:covers REQ-OAUTH2-005, RFC7636-VERIFY: 欠落、不一致、ダウングレードではコードと発行状態を変えない。
func TestExchangeCodePKCERefusalsLeaveCodeUnused(t *testing.T) {
	for _, tt := range []struct{ name, challenge, method, verifier, wantCode string }{
		{name: "missing verifier", challenge: "challenge", method: "S256", wantCode: "invalid_request"},
		{name: "wrong verifier", challenge: "challenge", method: "S256", verifier: "wrong-verifier", wantCode: "invalid_grant"},
		{name: "verifier without challenge", verifier: "unexpected-verifier", wantCode: "invalid_grant"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newExchangeFixture(t, []string{"openid"})
			ctx := testing_tenant.Default(t.Context())
			f.code.CodeChallenge, f.code.CodeChallengeMethod = tt.challenge, spec.CodeChallengeMethod(tt.method)
			if err := f.replaceCode(ctx, f.code); err != nil {
				t.Fatal(err)
			}
			out, err := ExchangeCodeForToken(ctx, f.deps, exchangeInput(tt.verifier))
			oauth, ok := errors.AsType[*OAuthError](err)
			if !ok || oauth.Code != tt.wantCode || out != nil {
				t.Fatalf("exchange=%+v err=%v, want %s", out, err, tt.wantCode)
			}
			stored, err := f.codeStore.Find(ctx, f.code.Code)
			if err != nil || stored.State != spec.AuthCodeRecordIssued || f.issuer.idTokenCalls != 0 || f.issuer.lastAccessTokenInput.Client != nil || len(f.emitted()) != 0 {
				t.Fatalf("code=%+v err=%v issuer=%+v events=%v", stored, err, f.issuer, f.emitted())
			}
		})
	}
}

// 拒否され、トークンは 1 本も発行されない。認可コードは消費されないので、正しい verifier
// なら後から交換できる。
//
// 拒否の型まで読むのは、`invalid_request` で落ちる実装 — 例えば verifier の長さ検査に
// 先に引っかかる実装 — と区別するためである。「トークンは発行されない」は応答の 3 本と
// イベントの双方で読む。エラーを返しつつ署名器を呼ぶ実装は、応答だけでは見分けられない。
//
//spec:covers EX-OAUTH2-005-06: 認可コードを誤った code_verifier で交換すると InvalidGrantError で
func TestExchangeCodePKCEFailureDoesNotConsumeCode(t *testing.T) {
	f := newExchangeFixture(t, []string{"openid"})
	refused, err := ExchangeCodeForToken(testing_tenant.Default(context.Background()), f.deps, exchangeInput("wrong-verifier"))
	if err == nil {
		t.Fatal("expected PKCE failure")
	}
	var oe *OAuthError
	if !errors.As(err, &oe) || oe.Code != "invalid_grant" {
		t.Fatalf("PKCE 不一致の拒否が invalid_grant ではない: %v", err)
	}
	if refused != nil {
		t.Fatalf("拒否された交換がトークンを返した: %+v", refused)
	}
	if emitted := f.emitted(); len(emitted) != 0 {
		t.Fatalf("拒否された交換がイベントを発行した: %v", emitted)
	}

	out, err := ExchangeCodeForToken(
		testing_tenant.Default(context.Background()),
		f.deps,
		exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"),
	)
	if err != nil {
		t.Fatalf("valid retry failed: %v", err)
	}
	if out.AccessToken == "" {
		t.Fatal("access token missing")
	}
}

// 認可コードの再交換は invalid_grant で拒否され、発行ファミリーのトークンは失効し、
// 失効した token ごとに TokenRevoked が発行される。
//
// 応答と保存先の状態だけを読むと、失効はするが通知を出さない実装と区別できない。
// RefreshTokenReuseDetected (検出の通知) と TokenRevoked (失効した token の記録) の
// 両方が揃うことを読む。
//
//spec:covers EX-OAUTH2-005-07: 同じ認可コードを照合の通る要求で 2 回交換すると 1 回目のレスポンスだけが access_token を含み、2 回目は InvalidGrantError で拒否され、1 回目の access_token の jti がその寿命の終わりまで失効の一覧に載り、発行ファミリーのトークンがすべて失効して RefreshTokenReuseDetected と TokenRevoked が発行される。
func TestExchangeCodeReplayRevokesRefreshFamily(t *testing.T) {
	f := newExchangeFixture(t, []string{"openid", "offline_access"})
	out, err := ExchangeCodeForToken(
		testing_tenant.Default(context.Background()),
		f.deps,
		exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if out.AccessToken == "" || out.RefreshToken == "" {
		t.Fatalf("1 回目がトークンを返していない: %+v", out)
	}
	*f.events = nil
	_, err = ExchangeCodeForToken(
		testing_tenant.Default(context.Background()),
		f.deps,
		exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"),
	)
	if err == nil {
		t.Fatal("expected replay rejection")
	}
	var oe *OAuthError
	if !errors.As(err, &oe) || oe.Code != "invalid_grant" {
		t.Fatalf("再交換の拒否が invalid_grant ではない: %v", err)
	}
	rec, err := f.refreshStore.FindByHash(testing_tenant.Default(context.Background()), oauthdomain.HashRefreshToken(out.RefreshToken))
	if err != nil {
		t.Fatal(err)
	}
	if rec == nil || !rec.Revoked {
		t.Fatal("refresh family was not revoked")
	}
	// 失効の一覧の期限が最初のアクセストークンの寿命の途中で切れると、失効が途中で外れる。
	if revoked, err := f.denylist.IsRevoked(testing_tenant.Default(context.Background()), "jti-1", time.Now().Add(599*time.Second)); err != nil || !revoked {
		t.Fatalf("1 回目のアクセストークンが寿命の終わりまで失効していない: revoked=%v err=%v", revoked, err)
	}
	emitted := f.emitted()
	if !slices.Contains(emitted, "RefreshTokenReuseDetected") {
		t.Fatalf("再交換の検出で RefreshTokenReuseDetected が発行されていない: %v", emitted)
	}
	if !slices.Contains(emitted, "TokenRevoked") {
		t.Fatalf("再交換の検出で TokenRevoked が発行されていない: %v", emitted)
	}
}

// 使用済みのコードを拾っただけの第三者や、期限の後に届いた再提示に、正当な利用者の
// トークンを失効させない。応答はどれも同じ invalid_grant なので、応答からは照合の結果を
// 読み取れないことも合わせて確かめる。
//
//spec:covers REQ-OAUTH2-005, EX-OAUTH2-005-11: 誤った PKCE verifier、別のクライアント、別の redirect_uri、期限の後の再提示は InvalidGrantError で拒否され、1 回目の access_token とリフレッシュトークンを失効させず、RefreshTokenReuseDetected と TokenRevoked を発行しない。
func TestExchangeCodeReplayRevokesOnlyForAValidRequestWithinTheCodeLifetime(t *testing.T) {
	const verifier = "verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"
	for _, tt := range []struct {
		name   string
		replay func(f exchangeFixture) ExchangeCodeInput
	}{
		{name: "wrong verifier", replay: func(exchangeFixture) ExchangeCodeInput {
			return exchangeInput("wrong-verifier")
		}},
		{name: "missing verifier", replay: func(exchangeFixture) ExchangeCodeInput {
			return exchangeInput("")
		}},
		{name: "other client", replay: func(exchangeFixture) ExchangeCodeInput {
			in := exchangeInput(verifier)
			in.ClientID = "other-client"
			return in
		}},
		{name: "other redirect_uri", replay: func(exchangeFixture) ExchangeCodeInput {
			in := exchangeInput(verifier)
			in.RedirectURI = "https://client.example/other"
			return in
		}},
		{name: "after expiry", replay: func(f exchangeFixture) ExchangeCodeInput {
			ctx := testing_tenant.Default(context.Background())
			redeemed, err := f.codeStore.Find(ctx, f.code.Code)
			if err != nil || redeemed == nil {
				t.Fatalf("redeemed code=%+v err=%v", redeemed, err)
			}
			// 境界ちょうどは期限の後として扱う。
			redeemed.ExpiresAt = time.Now().UTC().Truncate(time.Second)
			if err := f.replaceCode(ctx, redeemed); err != nil {
				t.Fatal(err)
			}
			return exchangeInput(verifier)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f := newExchangeFixture(t, []string{"openid", "offline_access"})
			ctx := testing_tenant.Default(context.Background())
			out, err := ExchangeCodeForToken(ctx, f.deps, exchangeInput(verifier))
			if err != nil {
				t.Fatal(err)
			}
			*f.events = nil

			_, err = ExchangeCodeForToken(ctx, f.deps, tt.replay(f))
			oauth, ok := errors.AsType[*OAuthError](err)
			if !ok || oauth.Code != "invalid_grant" {
				t.Fatalf("再提示の拒否が invalid_grant ではない: %v", err)
			}
			if revoked, err := f.denylist.IsRevoked(ctx, "jti-1", time.Now()); err != nil || revoked {
				t.Fatalf("1 回目のアクセストークンが失効した: revoked=%v err=%v", revoked, err)
			}
			rec, err := f.refreshStore.FindByHash(ctx, oauthdomain.HashRefreshToken(out.RefreshToken))
			if err != nil || rec == nil || rec.Revoked {
				t.Fatalf("1 回目のリフレッシュトークンが失効した: %+v err=%v", rec, err)
			}
			if emitted := f.emitted(); len(emitted) != 0 {
				t.Fatalf("失効させない再提示がイベントを発行した: %v", emitted)
			}
		})
	}
}

//spec:covers EX-OAUTH2-005-08: 発行から 60 秒を超えた認可コードの交換は InvalidGrantError で拒否され、記録の状態が Expired になる。
func TestExchangeCodeRejectsExpiredCode(t *testing.T) {
	// SCL invariant AuthorizationCodeTtl (60s)。expires_at を過去にしたコードは
	// invalid_grant で拒否され、family があれば失効する (RFC 9700 §4.10)。
	f := newExchangeFixture(t, []string{"openid"})
	f.code.IssuedAt = time.Now().Add(-90 * time.Second).UTC()
	f.code.ExpiresAt = time.Now().Add(-30 * time.Second).UTC()
	if err := f.replaceCode(testing_tenant.Default(context.Background()), f.code); err != nil {
		t.Fatal(err)
	}
	_, err := ExchangeCodeForToken(
		testing_tenant.Default(context.Background()),
		f.deps,
		exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"),
	)
	if err == nil {
		t.Fatal("expected invalid_grant for expired code")
	}
	var oe *OAuthError
	if !errors.As(err, &oe) || oe.Code != "invalid_grant" {
		t.Fatalf("unexpected error: %v", err)
	}
	// 応答が拒否になっただけでは、記録の状態を issued のまま放置する実装と区別できない。
	// 保存層から state を読み、宣言どおり Expired へ遷移したことを確かめる。
	got, err := f.codeStore.Find(testing_tenant.Default(context.Background()), f.code.Code)
	if err != nil {
		t.Fatal(err)
	}
	if got == nil || got.State != spec.AuthCodeRecordExpired {
		t.Fatalf("expired の遷移が実行されていない: %+v", got)
	}
}

func TestExchangeCodePropagatesNonceToIDToken(t *testing.T) {
	// OIDC Core §3.1.2.1。認可リクエストの nonce は ID トークンに伝播する。
	f := newExchangeFixture(t, []string{"openid"})
	nonce := "n-12345"
	f.code.Nonce = &nonce
	if err := f.replaceCode(testing_tenant.Default(context.Background()), f.code); err != nil {
		t.Fatal(err)
	}
	out, err := ExchangeCodeForToken(
		testing_tenant.Default(context.Background()),
		f.deps,
		exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"),
	)
	if err != nil {
		t.Fatalf("unexpected: %v", err)
	}
	if out.IDToken == "" {
		t.Fatal("id_token must be issued for openid scope")
	}
	if f.issuer.lastIDTokenInput.Nonce == nil || *f.issuer.lastIDTokenInput.Nonce != nonce {
		t.Fatalf("nonce not propagated to id_token: got %v", f.issuer.lastIDTokenInput.Nonce)
	}
}

func TestExchangeCodePropagatesSidToRefreshTokenAndIDToken(t *testing.T) {
	// AuthorizationCodeRecord.sid は発行 RefreshTokenRecord.sid と
	// id_token の sid claim にそのまま引き継がれる。
	f := newExchangeFixture(t, []string{"openid", "offline_access"})
	sid := "10000000-0000-4000-8000-000000000001"
	f.code.Sid = &sid
	pgstore.SeedSessions(t, pgstore.DefaultTenant, f.code.UserID, sid)
	clientSessions := pgstore.NewClientSessionStore(t)
	f.deps.ClientSessionStore = clientSessions
	if err := f.replaceCode(testing_tenant.Default(context.Background()), f.code); err != nil {
		t.Fatal(err)
	}
	out, err := ExchangeCodeForToken(
		testing_tenant.Default(context.Background()),
		f.deps,
		exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if f.issuer.lastIDTokenInput.Sid != sid {
		t.Fatalf("sid not propagated to id_token: got %q", f.issuer.lastIDTokenInput.Sid)
	}
	rec, err := f.refreshStore.FindByHash(testing_tenant.Default(context.Background()), oauthdomain.HashRefreshToken(out.RefreshToken))
	if err != nil {
		t.Fatal(err)
	}
	if rec == nil || rec.Sid == nil || *rec.Sid != sid {
		t.Fatalf("sid not propagated to refresh token record: got %v", rec)
	}
	participations, err := clientSessions.ListBySid(testing_tenant.Default(context.Background()), f.code.TenantID, sid)
	if err != nil {
		t.Fatal(err)
	}
	if len(participations) != 1 || participations[0].ClientID != f.code.ClientID || participations[0].FirstIssuedAt.IsZero() || participations[0].LastIssuedAt.IsZero() {
		t.Fatalf("unexpected client session: %+v", participations)
	}
}

func TestExchangeCodeIssuesTokensByScope(t *testing.T) {
	f := newExchangeFixture(t, []string{"profile"})
	out, err := ExchangeCodeForToken(
		testing_tenant.Default(context.Background()),
		f.deps,
		exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"),
	)
	if err != nil {
		t.Fatal(err)
	}
	if out.IDToken != "" || f.issuer.idTokenCalls != 0 {
		t.Fatal("id_token must require openid scope")
	}
	if out.RefreshToken != "" {
		t.Fatal("refresh_token must require offline_access scope")
	}
	// 認可コードは一度だけ交換できる。再利用が通ると、盗まれたコードから
	// 何度でもトークンを取れてしまう。
	if _, err := ExchangeCodeForToken(
		testing_tenant.Default(context.Background()),
		f.deps,
		exchangeInput("verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"),
	); err == nil {
		t.Fatal("replaying the authorization code must be rejected")
	}
}

// 認可コードの再提示 (revokeReplayedGrant) と refresh トークンの再利用
// (RefreshTokens の IsRefreshTokenReplay 分岐) は、どちらも「発行ファミリーの盗用を
// 検知した」という同じ状況を表す。片方だけを直すと、また片方が黙る ので、
// 検出時に発行するイベントの種別集合が経路をまたいで一致することをここで固定する。
func TestReplayDetectionEmitsTheSameEventTypesAcrossAuthorizationCodeAndRefreshTokenPaths(t *testing.T) {
	verifier := "verifier-of-sufficient-length-ABCDEFGHIJKLMNOPQRSTUVWXYZ"

	// 認可コード再提示の経路。
	var codeReplayTypes []string
	t.Run("認可コードの再提示", func(t *testing.T) {
		codeFixture := newExchangeFixture(t, []string{"openid", "offline_access"})
		if _, err := ExchangeCodeForToken(testing_tenant.Default(context.Background()), codeFixture.deps, exchangeInput(verifier)); err != nil {
			t.Fatalf("初回交換に失敗: %v", err)
		}
		*codeFixture.events = nil
		if _, err := ExchangeCodeForToken(testing_tenant.Default(context.Background()), codeFixture.deps, exchangeInput(verifier)); err == nil {
			t.Fatal("認可コードの再提示が拒否されない")
		}
		codeReplayTypes = uniqueEventTypes(codeFixture.emitted())
	})

	// refresh トークン再利用の経路。ローテーション後、使用済みの旧トークンを再提示する。
	refreshFixture := newExchangeFixture(t, []string{"openid", "offline_access"})
	out, err := ExchangeCodeForToken(testing_tenant.Default(context.Background()), refreshFixture.deps, exchangeInput(verifier))
	if err != nil {
		t.Fatalf("初回交換に失敗: %v", err)
	}
	refreshDeps := RefreshDeps{
		ClientRepo:   refreshFixture.deps.ClientRepo,
		UserRepo:     refreshFixture.deps.UserRepo,
		RefreshStore: refreshFixture.refreshStore,
		TokenIssuer:  refreshFixture.issuer,
		Emit:         refreshFixture.deps.Emit,
	}
	now := time.Now().UTC()
	if _, err := RefreshTokens(testing_tenant.Default(context.Background()), refreshDeps, RefreshInput{ClientID: "client", RefreshToken: out.RefreshToken}, now); err != nil {
		t.Fatalf("ローテーションに失敗: %v", err)
	}
	*refreshFixture.events = nil
	if _, err := RefreshTokens(testing_tenant.Default(context.Background()), refreshDeps, RefreshInput{ClientID: "client", RefreshToken: out.RefreshToken}, now); err == nil {
		t.Fatal("使用済みリフレッシュトークンの再提示が拒否されない")
	}
	refreshReplayTypes := uniqueEventTypes(refreshFixture.emitted())

	if !slices.Equal(codeReplayTypes, refreshReplayTypes) {
		t.Fatalf("再提示検出のイベント種別が経路で異なる: 認可コード=%v, refresh トークン=%v", codeReplayTypes, refreshReplayTypes)
	}
}

// uniqueEventTypes は発行順を無視して、重複を除いたイベント種別の集合を返す。
func uniqueEventTypes(eventTypes []string) []string {
	types := slices.Clone(eventTypes)
	slices.Sort(types)
	return slices.Compact(types)
}
