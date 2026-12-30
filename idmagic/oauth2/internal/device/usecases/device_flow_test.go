package usecases

// 主要ユースケース追跡: REQ-OAUTH2-027。

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"

	signingdomain "github.com/ambi/idmagic/idmagic/signingkeys/domain"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
)

type deviceFixture struct {
	deps        ExchangeDeviceCodeDeps
	requestDeps DeviceAuthorizationDeps
	verifyDeps  VerifyUserCodeDeps
}

func newDeviceFixture(t *testing.T) deviceFixture {
	t.Helper()
	return newDeviceFixtureWithGrants(t, spec.GrantDeviceCode, spec.GrantRefreshToken)
}

// newDeviceFixtureWithGrants は、"device-client" に grants だけを許可した fixture を返す。
func newDeviceFixtureWithGrants(t *testing.T, grants ...spec.GrantType) deviceFixture {
	t.Helper()
	clientRepo := pgstore.NewClientRepository(t)
	userRepo := idmanagement.NewPostgresModule(pgstore.DB(t)).UserRepo
	deviceStore := pgstore.NewDeviceCodeStore(t)
	refreshStore := pgstore.NewRefreshTokenStore(t)
	now := time.Now().UTC()
	clientRepo.Seed(&oauthdomain.OAuth2Client{
		ClientID: "device-client", ClientType: spec.ClientPublic,
		RedirectURIs: []string{"https://device.example/cb"},
		GrantTypes:   grants,
		ResponseTypes: []spec.ResponseType{
			spec.ResponseTypeCode,
		},
		TokenEndpointAuthMethod:  oauthdomain.AuthMethodNone,
		Scope:                    "openid profile offline_access",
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
	return deviceFixture{
		requestDeps: DeviceAuthorizationDeps{
			ClientRepo: clientRepo, DeviceCodeStore: deviceStore,
			BaseVerification: "https://idp.example/device",
		},
		verifyDeps: VerifyUserCodeDeps{DeviceCodeStore: deviceStore},
		deps: ExchangeDeviceCodeDeps{
			ClientRepo: clientRepo, UserRepo: userRepo, DeviceCodeStore: deviceStore,
			RefreshStore: refreshStore, TokenIssuer: &fakeTokenIssuer{},
		},
	}
}

func TestDeviceFlowPollingAndReplay(t *testing.T) {
	f := newDeviceFixture(t)
	t0 := time.Now().UTC()
	auth, err := RequestDeviceAuthorization(
		testing_tenant.Default(context.Background()),
		f.requestDeps,
		DeviceAuthorizationInput{ClientID: "device-client", Scope: "openid"},
		t0,
	)
	if err != nil {
		t.Fatal(err)
	}
	input := ExchangeDeviceCodeInput{ClientID: "device-client", DeviceCode: auth.DeviceCode}
	if _, err := ExchangeDeviceCode(testing_tenant.Default(context.Background()), f.deps, input, t0); oauthErrorCode(err) != "authorization_pending" {
		t.Fatalf("first poll: %v", err)
	}
	if _, err := ExchangeDeviceCode(testing_tenant.Default(context.Background()), f.deps, input, t0.Add(time.Second)); oauthErrorCode(err) != "slow_down" {
		t.Fatalf("fast poll: %v", err)
	}
	if _, err := ApproveUserCode(testing_tenant.Default(context.Background()), f.verifyDeps, newApplicationModule(t).Gate(nil, nil, nil, nil), ApproveUserCodeInput{UserCode: auth.UserCode, Authn: &authdomain.AuthenticationContext{UserID: pgstore.ID("user")}}, t0.Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
	out, err := ExchangeDeviceCode(testing_tenant.Default(context.Background()), f.deps, input, t0.Add(11*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if out.AccessToken == "" || out.IDToken == "" {
		t.Fatal("device exchange did not issue tokens")
	}
	if _, err := ExchangeDeviceCode(testing_tenant.Default(context.Background()), f.deps, input, t0.Add(20*time.Second)); oauthErrorCode(err) != "invalid_grant" {
		t.Fatalf("replay: %v", err)
	}
}

func TestDeviceAuthorizationRejectsUndeclaredScope(t *testing.T) {
	f := newDeviceFixture(t)
	_, err := RequestDeviceAuthorization(
		testing_tenant.Default(context.Background()),
		f.requestDeps,
		DeviceAuthorizationInput{ClientID: "device-client", Scope: "openid admin"},
		time.Now(),
	)
	if oauthErrorCode(err) != "invalid_scope" {
		t.Fatalf("got %v", err)
	}
}

func TestDeviceFlowDeny(t *testing.T) {
	f := newDeviceFixture(t)
	t0 := time.Now().UTC()
	ctx := tenantContext(tenancydomain.DefaultTenantID)

	auth, err := RequestDeviceAuthorization(
		ctx,
		f.requestDeps,
		DeviceAuthorizationInput{ClientID: "device-client", Scope: "openid"},
		t0,
	)
	if err != nil {
		t.Fatal(err)
	}

	// 正常に拒否
	var emitted []spec.DomainEvent
	f.verifyDeps.Emit = func(e spec.DomainEvent) {
		emitted = append(emitted, e)
	}
	err = DenyUserCode(ctx, f.verifyDeps, auth.UserCode, pgstore.ID("user"), t0)
	if err != nil {
		t.Fatal(err)
	}

	// 状態が Denied であることの確認
	rec, _ := f.verifyDeps.DeviceCodeStore.FindByUserCode(ctx, oauthdomain.NormalizeUserCode(auth.UserCode))
	if rec.State != spec.DeviceFlowDenied {
		t.Errorf("expected state DeviceFlowDenied, got %v", rec.State)
	}
	if len(emitted) != 1 {
		t.Fatalf("expected 1 event, got %d", len(emitted))
	}

	// 存在しないUserCodeの拒否
	err = DenyUserCode(ctx, f.verifyDeps, "ABCD-EFGH", pgstore.ID("user"), t0)
	if oauthErrorCode(err) != "invalid_request" {
		t.Errorf("expected invalid_request error, got %v", err)
	}

	// すでに拒否済みのものを再度拒否しようとすると遷移エラー
	err = DenyUserCode(ctx, f.verifyDeps, auth.UserCode, pgstore.ID("user"), t0)
	if oauthErrorCode(err) != "invalid_request" {
		t.Errorf("expected invalid_request error, got %v", err)
	}

	// ZeroTime での呼び出しパス
	err = DenyUserCode(ctx, f.verifyDeps, "ABCD-EFGH", pgstore.ID("user"), time.Time{})
	if err == nil {
		t.Error("expected error for non-existent code, got nil")
	}
}

// approveDeviceCode は scope でデバイス認可を要求し、時刻 at に承認した device_code を返す。
func approveDeviceCode(t *testing.T, f deviceFixture, scope string, at time.Time) string {
	t.Helper()
	auth, err := RequestDeviceAuthorization(testing_tenant.Default(context.Background()), f.requestDeps, DeviceAuthorizationInput{ClientID: "device-client", Scope: scope}, at)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ApproveUserCode(testing_tenant.Default(context.Background()), f.verifyDeps, newApplicationModule(t).Gate(nil, nil, nil, nil), ApproveUserCodeInput{UserCode: auth.UserCode, Authn: &authdomain.AuthenticationContext{UserID: pgstore.ID("user")}}, at); err != nil {
		t.Fatal(err)
	}
	return auth.DeviceCode
}

//spec:covers REQ-OAUTH2-021, REQ-OAUTH2-027: device_code の交換は refresh_token のグラントを許可したクライアントの offline_access のスコープのときだけリフレッシュトークンを返して保存し、RefreshTokenIssued を発行し、グラントのないクライアントでは応答とアクセストークンのスコープから offline_access を除く
func TestExchangeDeviceCodeIssuesARefreshTokenOnlyForOfflineAccess(t *testing.T) {
	withRefresh := []spec.GrantType{spec.GrantDeviceCode, spec.GrantRefreshToken}
	cases := []struct {
		name        string
		grants      []spec.GrantType
		scope       string
		wantRefresh bool
		wantScope   string
	}{
		{"openid", withRefresh, "openid", false, "openid"},
		{"openid offline_access", withRefresh, "openid offline_access", true, "openid offline_access"},
		{"offline_access without the refresh_token grant", []spec.GrantType{spec.GrantDeviceCode}, "openid offline_access", false, "openid"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newDeviceFixtureWithGrants(t, tc.grants...)
			var emitted []spec.DomainEvent
			f.deps.Emit = func(e spec.DomainEvent) { emitted = append(emitted, e) }
			now := time.Now().UTC()
			deviceCode := approveDeviceCode(t, f, tc.scope, now)

			out, err := ExchangeDeviceCode(testing_tenant.Default(context.Background()), f.deps, ExchangeDeviceCodeInput{ClientID: "device-client", DeviceCode: deviceCode}, now)
			if err != nil {
				t.Fatal(err)
			}
			if out.AccessToken == "" || out.IDToken == "" {
				t.Fatalf("result = %+v", out)
			}
			issuer := f.deps.TokenIssuer.(*fakeTokenIssuer)
			if out.Scope != tc.wantScope || strings.Join(issuer.lastAccessTokenInput.Scopes, " ") != tc.wantScope {
				t.Fatalf("scope = %q, access token scopes = %v, want %q", out.Scope, issuer.lastAccessTokenInput.Scopes, tc.wantScope)
			}
			var types []string
			for _, e := range emitted {
				types = append(types, e.EventType())
			}
			rec, _ := f.deps.DeviceCodeStore.FindByDeviceCodeHash(testing_tenant.Default(context.Background()), oauthdomain.HashDeviceCode(deviceCode))
			if rec.State != spec.DeviceFlowExchanged {
				t.Fatalf("state = %v", rec.State)
			}
			if !tc.wantRefresh {
				if out.RefreshToken != "" || rec.IssuedFamilyID != nil {
					t.Fatalf("refresh token = %q, issued family = %v, want none", out.RefreshToken, rec.IssuedFamilyID)
				}
				if strings.Join(types, ",") != "AccessTokenIssued" {
					t.Fatalf("events = %v", types)
				}
				return
			}
			stored, err := f.deps.RefreshStore.FindByHash(testing_tenant.Default(context.Background()), oauthdomain.HashRefreshToken(out.RefreshToken))
			if err != nil || stored == nil {
				t.Fatalf("refresh record: %v %v", stored, err)
			}
			if stored.ClientID != "device-client" || stored.UserID != pgstore.ID("user") || strings.Join(stored.Scopes, " ") != tc.scope {
				t.Fatalf("refresh record = %+v", stored)
			}
			if strings.Join(types, ",") != "AccessTokenIssued,RefreshTokenIssued" {
				t.Fatalf("events = %v", types)
			}
			if issued := emitted[1].(*oauthdomain.RefreshTokenIssued); issued.FamilyID != stored.FamilyID || issued.TokenID != stored.ID {
				t.Fatalf("RefreshTokenIssued = %+v, record = %+v", issued, stored)
			}
			if rec.IssuedFamilyID == nil || *rec.IssuedFamilyID != stored.FamilyID {
				t.Fatalf("issued family = %v, want %s", rec.IssuedFamilyID, stored.FamilyID)
			}
		})
	}
}

//spec:covers REQ-OAUTH2-027: 有効期間内の user_code の拒否は記録を Denied にし、期間を過ぎた user_code の拒否は expired_token で拒否して記録もイベントも変えない
func TestDenyUserCodeRefusesAnExpiredUserCode(t *testing.T) {
	cases := []struct {
		name      string
		after     time.Duration
		wantError string
		wantState spec.DeviceCodeFlowState
		wantEvent int
	}{
		{"within the lifetime", time.Second, "", spec.DeviceFlowDenied, 1},
		{"after the lifetime", oauthdomain.DeviceCodeTTL + time.Second, "expired_token", spec.DeviceFlowIssued, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newDeviceFixture(t)
			ctx := tenantContext(tenancydomain.DefaultTenantID)
			t0 := time.Now().UTC()
			auth, err := RequestDeviceAuthorization(ctx, f.requestDeps, DeviceAuthorizationInput{ClientID: "device-client", Scope: "openid"}, t0)
			if err != nil {
				t.Fatal(err)
			}
			var emitted []spec.DomainEvent
			f.verifyDeps.Emit = func(e spec.DomainEvent) { emitted = append(emitted, e) }

			err = DenyUserCode(ctx, f.verifyDeps, auth.UserCode, pgstore.ID("user"), t0.Add(tc.after))
			if oauthErrorCode(err) != tc.wantError || (tc.wantError == "" && err != nil) {
				t.Fatalf("err = %v, want %q", err, tc.wantError)
			}
			rec, _ := f.verifyDeps.DeviceCodeStore.FindByUserCode(ctx, oauthdomain.NormalizeUserCode(auth.UserCode))
			if rec.State != tc.wantState {
				t.Fatalf("state = %v, want %v", rec.State, tc.wantState)
			}
			if len(emitted) != tc.wantEvent {
				t.Fatalf("events = %v", emitted)
			}
		})
	}
}

func oauthErrorCode(err error) string {
	if oauthErr, ok := errors.AsType[*OAuthError](err); ok {
		return oauthErr.Code
	}
	return ""
}
