package usecases

// RFC 8707 resource indicator を device_code グラントへ拡張する。
// M2M/CLI パターンでも 1 トークン = 1 McpResourceServer の audience 限定を
// fail-closed で強制する。既存の resource 未指定クライアントの挙動は無変更。

import (
	"context"
	"testing"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"

	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"
	"github.com/ambi/idmagic/idmagic/application"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauth2memory "github.com/ambi/idmagic/idmagic/oauth2/internal/db_memory"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// everyAssignment は、接続先のすべてのスコープをどの主体にも許す割当である。
type everyAssignment struct{}

func (everyAssignment) CheckRelation(context.Context, accessports.RelationCheck) (accessports.RelationDecision, error) {
	return accessports.RelationDecision{Permitted: true}, nil
}

// newApprovedDeviceFixture は device_flow_test.go の newDeviceFixture と同様の
// client/user を持ち、offline_access を含めて user_code 承認済みの device_code をあらかじめ用意する。
func newApprovedDeviceFixture(t *testing.T, mcpResourceServerRepo *oauth2memory.McpResourceServerRepository) (deviceFixture, string) {
	t.Helper()
	f := newDeviceFixture()
	f.deps.McpResourceServerRepo = mcpResourceServerRepo
	f.deps.Narrower = ScopeNarrower{Servers: mcpResourceServerRepo, Relations: everyAssignment{}, Applications: everyApplication{}}

	now := time.Now().UTC()
	out, err := RequestDeviceAuthorization(testing_tenant.Default(context.Background()), f.requestDeps, DeviceAuthorizationInput{
		ClientID: "device-client", Scope: "openid offline_access",
	}, now)
	if err != nil {
		t.Fatalf("RequestDeviceAuthorization: %v", err)
	}
	if _, err := ApproveUserCode(testing_tenant.Default(context.Background()), f.verifyDeps, application.NewMemoryModule().Gate(nil, nil, nil, nil), ApproveUserCodeInput{UserCode: out.UserCode, Authn: &authdomain.AuthenticationContext{UserID: "user"}}, now); err != nil {
		t.Fatalf("ApproveUserCode: %v", err)
	}
	return f, out.DeviceCode
}

func TestExchangeDeviceCode_unregisteredResource_rejectedAsInvalidTarget(t *testing.T) {
	f, deviceCode := newApprovedDeviceFixture(t, oauth2memory.NewMcpResourceServerRepository())
	_, err := ExchangeDeviceCode(testing_tenant.Default(context.Background()), f.deps, ExchangeDeviceCodeInput{
		ClientID: "device-client", DeviceCode: deviceCode,
		Resource: []string{"https://mcp.example.com/unknown"},
	}, time.Now().UTC())
	assertOAuthError(t, err, "invalid_target")
}

//spec:covers REQ-OAUTH2-010, REQ-OAUTH2-137: 証明が必須の接続先で拒否しても device_code を消費せず、不要の接続先では Bearer を返す。
func TestDeviceResourceDPoPPolicy(t *testing.T) {
	for _, required := range []bool{true, false} {
		t.Run(map[bool]string{true: "required", false: "bearer"}[required], func(t *testing.T) {
			repo := oauth2memory.NewMcpResourceServerRepository()
			resource := "https://mcp.example.com/tools"
			repo.Seed(&oauthdomain.McpResourceServer{ID: "tools", Resource: resource, Scopes: []string{"openid"}, State: oauthdomain.McpResourceServerActive, DPoPRequired: &required})
			f, code := newApprovedDeviceFixture(t, repo)
			in := ExchangeDeviceCodeInput{ClientID: "device-client", DeviceCode: code, Resource: []string{resource}}
			ctx := testing_tenant.Default(t.Context())
			if required {
				if out, err := ExchangeDeviceCode(ctx, f.deps, in, time.Now().UTC()); err == nil || out != nil {
					t.Fatalf("missing proof: out=%v err=%v", out, err)
				}
			}
			in.ProofJKT = "client-key"
			out, err := ExchangeDeviceCode(ctx, f.deps, in, time.Now().UTC())
			if err != nil {
				t.Fatal(err)
			}
			if out.TokenType != map[bool]string{true: "DPoP", false: "Bearer"}[required] {
				t.Fatalf("token=%+v", out)
			}
			record, err := f.deps.RefreshStore.FindByHash(ctx, oauthdomain.HashRefreshToken(out.RefreshToken))
			if err != nil || record == nil || record.SenderConstraint == nil || record.SenderConstraint.JKT != "client-key" {
				t.Fatalf("refresh=%+v err=%v", record, err)
			}
		})
	}
}

func TestExchangeDeviceCode_registeredResource_boundAudienceAndRefreshRecord(t *testing.T) {
	repo := oauth2memory.NewMcpResourceServerRepository()
	repo.Seed(&oauthdomain.McpResourceServer{
		ID: "rs-1", Resource: "https://mcp.example.com/tools", DPoPRequired: new(false),
		Name: "Tools", Scopes: []string{"openid", "offline_access"}, State: oauthdomain.McpResourceServerActive,
	})
	f, deviceCode := newApprovedDeviceFixture(t, repo)

	out, err := ExchangeDeviceCode(testing_tenant.Default(context.Background()), f.deps, ExchangeDeviceCodeInput{
		ClientID: "device-client", DeviceCode: deviceCode,
		Resource: []string{"https://mcp.example.com/tools"},
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	issuer := f.deps.TokenIssuer.(*fakeTokenIssuer)
	if len(issuer.lastAccessTokenInput.Audiences) != 1 || issuer.lastAccessTokenInput.Audiences[0] != "https://mcp.example.com/tools" {
		t.Fatalf("expected audience to be bound to resource, got %v", issuer.lastAccessTokenInput.Audiences)
	}

	// 発行された refresh token record にも resource が伝播しているはず (rotation で保持するため)。
	hash := oauthdomain.HashRefreshToken(out.RefreshToken)
	rec, err := f.deps.RefreshStore.FindByHash(testing_tenant.Default(context.Background()), hash)
	if err != nil || rec == nil {
		t.Fatalf("expected refresh token record to be findable: %v", err)
	}
	if rec.Resource == nil || *rec.Resource != "https://mcp.example.com/tools" {
		t.Fatalf("expected refresh token record to carry resource, got %v", rec.Resource)
	}
}

func TestExchangeDeviceCode_noResource_unaffected(t *testing.T) {
	f, deviceCode := newApprovedDeviceFixture(t, oauth2memory.NewMcpResourceServerRepository())
	out, err := ExchangeDeviceCode(testing_tenant.Default(context.Background()), f.deps, ExchangeDeviceCodeInput{
		ClientID: "device-client", DeviceCode: deviceCode,
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	issuer := f.deps.TokenIssuer.(*fakeTokenIssuer)
	if len(issuer.lastAccessTokenInput.Audiences) != 0 {
		t.Fatalf("expected no explicit audience binding, got %v", issuer.lastAccessTokenInput.Audiences)
	}
	if out.AccessToken == "" {
		t.Fatal("access token missing")
	}
}

// everyApplication は、どのクライアントにも Application が関連付いている状態を模す。
type everyApplication struct{}

func (everyApplication) HasApplication(context.Context, string, appdomain.ApplicationProtocolType, string) (bool, error) {
	return true, nil
}
