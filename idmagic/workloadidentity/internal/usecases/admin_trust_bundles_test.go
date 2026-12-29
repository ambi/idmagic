package usecases_test

// 主要ユースケース追跡: REQ-WORKLOADIDENTITY-008。

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/clock"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	"github.com/ambi/idmagic/idmagic/workloadidentity/internal/db_postgres"
	workloadusecases "github.com/ambi/idmagic/idmagic/workloadidentity/internal/usecases"
)

func withTenant(tenantID string) context.Context {
	return tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{ID: tenantID}, "https://idp.example", "")
}

func newAdminDeps(t *testing.T) workloadusecases.AdminWorkloadIdentityDeps {
	t.Helper()
	return workloadusecases.AdminWorkloadIdentityDeps{
		TrustBundleRepo: &db_postgres.WorkloadTrustBundleRepository{Pool: rows.Isolated(t)},
		BindingRepo:     &db_postgres.AgentWorkloadBindingRepository{Pool: rows.Isolated(t)},
	}
}

func validRegisterInput() workloadusecases.RegisterWorkloadTrustBundleInput {
	uri := "https://issuer.example/jwks.json"
	return workloadusecases.RegisterWorkloadTrustBundleInput{
		Name: "prod-cluster", TrustDomain: "example.org", Issuer: "https://issuer.example",
		JWKSURI: &uri, AcceptedAudiences: []string{"https://idmagic.example/token"},
	}
}

//spec:covers REQ-WORKLOADIDENTITY-008: 同一テナント内で名前または発行者が重複する信頼設定を保存しない。
func TestRegisterWorkloadTrustBundle(t *testing.T) {
	deps := newAdminDeps(t)
	ctx := withTenant(rows.ID("tenant-a"))
	now := clock.Now()

	bundle, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps, validRegisterInput(), now)
	if err != nil {
		t.Fatalf("RegisterWorkloadTrustBundle: %v", err)
	}
	if bundle.Status != "enabled" {
		t.Fatalf("Status = %q, want enabled", bundle.Status)
	}

	//spec:covers EX-WORKLOADIDENTITY-008-02: `jwks_uri` と `jwks` のどちらも無い登録要求は拒否される。
	// 固定しているのは、署名検証の鍵の入手先が無い信頼設定を保存しないことである。鍵の
	// 入手先が空のまま保存できると、その信頼設定は「発行者名が一致すれば通る」設定になる。
	t.Run("rejects missing jwks source", func(t *testing.T) {
		in := validRegisterInput()
		in.Name = "other"
		in.Issuer = "https://other.example"
		in.JWKSURI = nil
		if _, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps, in, now); !errors.Is(err, workloadusecases.ErrTrustBundleMissingJWKS) {
			t.Fatalf("err = %v, want ErrTrustBundleMissingJWKS", err)
		}
	})

	//spec:covers EX-WORKLOADIDENTITY-008-04: `jwks_uri` と `jwks` の両方を指定した登録要求は拒否される。
	// 両方を保存すると、検証はインラインの鍵を使うのに画面は URL を示し、管理者が検証の鍵を読み違える。
	t.Run("rejects both jwks sources", func(t *testing.T) {
		in := validRegisterInput()
		in.Name = "both"
		in.Issuer = "https://both.example"
		in.JWKS = map[string]any{"keys": []any{}}
		if _, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps, in, now); !errors.Is(err, workloadusecases.ErrTrustBundleJWKSSourceConflict) {
			t.Fatalf("err = %v, want ErrTrustBundleJWKSSourceConflict", err)
		}
	})

	//spec:covers REQ-WORKLOADIDENTITY-008: 空の jwks_uri は指定しなかったものとして扱い、取得元のない登録を拒否する。
	t.Run("treats an empty jwks_uri as missing", func(t *testing.T) {
		in := validRegisterInput()
		in.Name = "empty-uri"
		in.Issuer = "https://empty-uri.example"
		in.JWKSURI = new("")
		if _, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps, in, now); !errors.Is(err, workloadusecases.ErrTrustBundleMissingJWKS) {
			t.Fatalf("err = %v, want ErrTrustBundleMissingJWKS", err)
		}
	})

	t.Run("rejects duplicate name in the same tenant", func(t *testing.T) {
		in := validRegisterInput()
		in.Issuer = "https://different-issuer.example"
		if _, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps, in, now); !errors.Is(err, workloadusecases.ErrTrustBundleNameConflict) {
			t.Fatalf("err = %v, want ErrTrustBundleNameConflict", err)
		}
	})

	//spec:covers EX-WORKLOADIDENTITY-008-03: 同じテナント内に同じ発行者の信頼設定がすでにあれば、
	// 名前が違っても拒否される。固定しているのは、発行者がテナント内で一意だということである。
	// 重複を許すと、`iss` から信頼設定を引く経路がどちらを選ぶかで検証結果が変わる。直後の
	// 「別テナントなら通る」対照が、一意性の範囲がテナント内であることを示す。
	t.Run("rejects duplicate issuer in the same tenant", func(t *testing.T) {
		in := validRegisterInput()
		in.Name = "different-name"
		if _, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps, in, now); !errors.Is(err, workloadusecases.ErrTrustBundleIssuerConflict) {
			t.Fatalf("err = %v, want ErrTrustBundleIssuerConflict", err)
		}
	})

	t.Run("allows the same issuer in a different tenant", func(t *testing.T) {
		otherCtx := withTenant(rows.ID("tenant-b"))
		if _, err := workloadusecases.RegisterWorkloadTrustBundle(otherCtx, deps, validRegisterInput(), now); err != nil {
			t.Fatalf("cross-tenant registration should succeed: %v", err)
		}
	})
}

func TestGetWorkloadTrustBundle_CrossTenantIsNotFound(t *testing.T) {
	deps := newAdminDeps(t)
	now := clock.Now()
	bundle, err := workloadusecases.RegisterWorkloadTrustBundle(withTenant(rows.ID("tenant-a")), deps, validRegisterInput(), now)
	if err != nil {
		t.Fatalf("RegisterWorkloadTrustBundle: %v", err)
	}
	if _, err := workloadusecases.GetWorkloadTrustBundle(withTenant(rows.ID("tenant-b")), deps, bundle.ID); !errors.Is(err, workloadusecases.ErrTrustBundleNotFound) {
		t.Fatalf("err = %v, want ErrTrustBundleNotFound", err)
	}
}

// 関連付けが交換に使えなくなり、再有効化すると戻る。3 つの遷移それぞれについて、発行される
// イベントと、後続の交換可否という実際の効果の両方を固定する。
//
// イベントだけを観測すると、状態を書き戻さずにイベントだけ出す実装が緑になる。交換可否だけを
// 観測すると、状態は変わるのに誰にも通知されない実装が緑になる。具体例の Then が両方を
// 言っているので、観測も両方要る。
//
//spec:covers EX-WORKLOADIDENTITY-008-01: 登録した信頼設定は `enabled` で始まり、無効化すると配下の
func TestWorkloadTrustBundleDisableEnableLifecycle(t *testing.T) {
	// 観測すべき最終効果は「状態変更が後続の交換可否に反映される」ことなので、
	// 検証側と同じ repository を共有し、状態を変えるたびに交換を試す。
	f := newFixture(t)
	var events []string
	deps := workloadusecases.AdminWorkloadIdentityDeps{
		TrustBundleRepo: f.deps.TrustBundleRepo,
		BindingRepo:     f.deps.BindingRepo,
		Emit:            func(e spec.DomainEvent) { events = append(events, e.EventType()) },
	}
	ctx := withTenant(testTenant)
	now := f.now
	bundle, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps, validRegisterInput(), now)
	if err != nil {
		t.Fatalf("RegisterWorkloadTrustBundle: %v", err)
	}
	f.registerAgent(t, rows.ID("agent_1"), true)
	f.registerBinding(t, bundle.ID, "spiffe://example.org/ns/prod/sa/*", rows.ID("agent_1"))
	token := signSVID(t, f.key, f.kid, testIssuer, f.now, f.now.Add(10*time.Minute))
	exchange := func() error {
		_, err := workloadusecases.VerifyWorkloadAttestation(
			context.Background(), f.deps, testTenant,
			workloadusecases.VerifyWorkloadAttestationInput{ClientID: "agent_1-client", SubjectToken: token}, f.now,
		)
		return err
	}
	if err := exchange(); err != nil {
		t.Fatalf("exchange while enabled: %v", err)
	}

	disabled, err := workloadusecases.DisableWorkloadTrustBundle(ctx, deps, bundle.ID, now)
	if err != nil {
		t.Fatalf("DisableWorkloadTrustBundle: %v", err)
	}
	if disabled.IsEnabled() {
		t.Fatal("expected bundle to be disabled")
	}
	if err := exchange(); err == nil {
		t.Fatal("a disabled trust bundle must stop the credential exchange")
	}

	enabled, err := workloadusecases.EnableWorkloadTrustBundle(ctx, deps, bundle.ID, now)
	if err != nil {
		t.Fatalf("EnableWorkloadTrustBundle: %v", err)
	}
	if !enabled.IsEnabled() {
		t.Fatal("expected bundle to be enabled again")
	}
	if err := exchange(); err != nil {
		t.Fatalf("exchange after re-enabling: %v", err)
	}

	want := []string{"WorkloadTrustBundleConfigured", "WorkloadTrustBundleDisabled", "WorkloadTrustBundleEnabled"}
	if !slices.Equal(events, want) {
		t.Fatalf("events = %v, want %v", events, want)
	}
}

func TestUpdateWorkloadTrustBundlePreservesIssuer(t *testing.T) {
	deps := newAdminDeps(t)
	ctx := withTenant(rows.ID("tenant-a"))
	now := clock.Now()
	bundle, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps, validRegisterInput(), now)
	if err != nil {
		t.Fatalf("RegisterWorkloadTrustBundle: %v", err)
	}
	newName := "prod-cluster-renamed"
	updated, err := workloadusecases.UpdateWorkloadTrustBundle(ctx, deps, bundle.ID, workloadusecases.UpdateWorkloadTrustBundleInput{Name: &newName}, now)
	if err != nil {
		t.Fatalf("UpdateWorkloadTrustBundle: %v", err)
	}
	if updated.Name != newName {
		t.Fatalf("Name = %q, want %q", updated.Name, newName)
	}
	if updated.Issuer != bundle.Issuer {
		t.Fatalf("Issuer changed: %q -> %q", bundle.Issuer, updated.Issuer)
	}
}

// 取得元を一方に限らないと、検証が使う鍵（インライン）と画面に示す取得元（URL）が食い違う。
//
//spec:covers REQ-WORKLOADIDENTITY-008: 更新で取得元を指定すると、もう一方の取得元を消し、両方の指定は拒否する。
func TestUpdateWorkloadTrustBundleSwitchesJWKSSource(t *testing.T) {
	deps := newAdminDeps(t)
	ctx := withTenant(rows.ID("tenant-a"))
	now := clock.Now()
	bundle, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps, validRegisterInput(), now)
	if err != nil {
		t.Fatalf("RegisterWorkloadTrustBundle: %v", err)
	}
	inline := map[string]any{"keys": []any{map[string]any{"kty": "OKP", "crv": "Ed25519", "x": "11qYAYKxCrfVS_7TyWQHOg7hcvPapiMlrwIaaPcHURo"}}}

	toInline, err := workloadusecases.UpdateWorkloadTrustBundle(ctx, deps, bundle.ID, workloadusecases.UpdateWorkloadTrustBundleInput{JWKS: inline}, now)
	if err != nil {
		t.Fatalf("switch to inline: %v", err)
	}
	if toInline.JWKSURI != nil || toInline.JWKS == nil {
		t.Fatalf("after switching to inline: jwks_uri=%v jwks=%v, want only jwks", toInline.JWKSURI, toInline.JWKS)
	}

	uri := "https://issuer.example/rotated-jwks.json"
	toURI, err := workloadusecases.UpdateWorkloadTrustBundle(ctx, deps, bundle.ID, workloadusecases.UpdateWorkloadTrustBundleInput{JWKSURI: &uri}, now)
	if err != nil {
		t.Fatalf("switch to uri: %v", err)
	}
	if toURI.JWKS != nil || toURI.JWKSURI == nil || *toURI.JWKSURI != uri {
		t.Fatalf("after switching to uri: jwks_uri=%v jwks=%v, want only jwks_uri", toURI.JWKSURI, toURI.JWKS)
	}

	// 空の jwks_uri は指定しなかったものとして扱い、今の取得元を保つ。
	empty := ""
	kept, err := workloadusecases.UpdateWorkloadTrustBundle(ctx, deps, bundle.ID, workloadusecases.UpdateWorkloadTrustBundleInput{JWKSURI: &empty}, now)
	if err != nil {
		t.Fatalf("empty jwks_uri: %v", err)
	}
	if kept.JWKSURI == nil || *kept.JWKSURI != uri {
		t.Fatalf("empty jwks_uri changed the source: %v", kept.JWKSURI)
	}

	if _, err := workloadusecases.UpdateWorkloadTrustBundle(ctx, deps, bundle.ID, workloadusecases.UpdateWorkloadTrustBundleInput{JWKSURI: &uri, JWKS: inline}, now); !errors.Is(err, workloadusecases.ErrTrustBundleJWKSSourceConflict) {
		t.Fatalf("both sources: err = %v, want ErrTrustBundleJWKSSourceConflict", err)
	}
	stored, err := workloadusecases.GetWorkloadTrustBundle(ctx, deps, bundle.ID)
	if err != nil {
		t.Fatalf("GetWorkloadTrustBundle: %v", err)
	}
	if stored.JWKS != nil || stored.JWKSURI == nil || *stored.JWKSURI != uri {
		t.Fatalf("rejected update changed the bundle: jwks_uri=%v jwks=%v", stored.JWKSURI, stored.JWKS)
	}
}

// TestDeleteWorkloadTrustBundleCascadesBindings — SCL WorkloadTrustBundleLifecycle
// 「削除は... 配下の binding を cascade で削除する」を usecase 層でも検証する。
func TestDeleteWorkloadTrustBundleCascadesBindings(t *testing.T) {
	agentDeps := newAdminBindingDeps(t)
	ctx := withTenant(rows.ID("tenant-a"))
	now := clock.Now()
	bundle, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, agentDeps.AdminWorkloadIdentityDeps, validRegisterInput(), now)
	if err != nil {
		t.Fatalf("RegisterWorkloadTrustBundle: %v", err)
	}
	agentID := seedActiveAgent(ctx, t, agentDeps.AgentRepo, rows.ID("tenant-a"))
	binding, err := workloadusecases.CreateAgentWorkloadBinding(ctx, agentDeps, bundle.ID, workloadusecases.CreateAgentWorkloadBindingInput{
		SubjectPattern: "spiffe://example.org/ns/prod/sa/*", AgentID: agentID,
	}, now)
	if err != nil {
		t.Fatalf("CreateAgentWorkloadBinding: %v", err)
	}

	if err := workloadusecases.DeleteWorkloadTrustBundle(ctx, agentDeps.AdminWorkloadIdentityDeps, bundle.ID, now); err != nil {
		t.Fatalf("DeleteWorkloadTrustBundle: %v", err)
	}
	remaining, err := agentDeps.BindingRepo.FindByID(ctx, rows.ID("tenant-a"), binding.ID)
	if err != nil {
		t.Fatalf("FindByID: %v", err)
	}
	if remaining != nil {
		t.Fatal("expected binding to be cascade-deleted with its trust bundle")
	}
}

func TestRefreshWorkloadTrustBundleJWKS(t *testing.T) {
	deps := newAdminDeps(t)
	ctx := withTenant(rows.ID("tenant-a"))
	now := clock.Now()
	bundle, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps, validRegisterInput(), now)
	if err != nil {
		t.Fatalf("RegisterWorkloadTrustBundle: %v", err)
	}

	t.Run("reachable updates jwks_cached_at", func(t *testing.T) {
		deps.FetchJWKS = func(context.Context, *workloaddomain.WorkloadTrustBundle) ([]map[string]any, error) {
			return []map[string]any{{"kid": "k1"}}, nil
		}
		res, err := workloadusecases.RefreshWorkloadTrustBundleJWKS(ctx, deps, bundle.ID, now)
		if err != nil {
			t.Fatalf("RefreshWorkloadTrustBundleJWKS: %v", err)
		}
		if !res.Reachable || res.KeyCount != 1 {
			t.Fatalf("res = %+v", res)
		}
	})
}

//spec:covers REQ-WORKLOADIDENTITY-008, REQ-WORKLOADIDENTITY-018: JWKS の取得中の無効化と設定の編集を保ち、取得した鍵と時刻だけを記録する。取得中に jwks_uri が変わったら、古い取得元の鍵を記録しない。
func TestJWKSRefreshPreservesConcurrentConfigurationChanges(t *testing.T) {
	for _, tc := range []struct {
		name       string
		changeURI  bool
		wantStored bool
	}{
		{name: "jwks_uri 以外の編集", wantStored: true},
		{name: "jwks_uri の変更", changeURI: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			deps := newAdminDeps(t)
			ctx := withTenant(rows.ID("tenant-a"))
			now := time.Date(2026, 10, 21, 0, 0, 0, 0, time.UTC)
			bundle, err := workloadusecases.RegisterWorkloadTrustBundle(ctx, deps, validRegisterInput(), now)
			if err != nil {
				t.Fatal(err)
			}
			fetchedKeys := []map[string]any{{"kid": "fetched-key"}}
			var edited *workloaddomain.WorkloadTrustBundle
			deps.FetchJWKS = func(ctx context.Context, fetched *workloaddomain.WorkloadTrustBundle) ([]map[string]any, error) {
				if fetched.ID != bundle.ID || fetched.TenantID != rows.ID("tenant-a") || fetched.JWKSURI == nil || *fetched.JWKSURI != *bundle.JWKSURI {
					t.Fatalf("取得元=%+v, want the original trust bundle", fetched)
				}
				if _, err := workloadusecases.DisableWorkloadTrustBundle(ctx, deps, bundle.ID, now.Add(time.Minute)); err != nil {
					t.Fatal(err)
				}
				in := workloadusecases.UpdateWorkloadTrustBundleInput{
					Name: new("edited while fetching"), AcceptedAudiences: []string{"replacement-audience"},
				}
				if tc.changeURI {
					in.JWKSURI = new("https://issuer.example/replacement-jwks")
				}
				edited, err = workloadusecases.UpdateWorkloadTrustBundle(ctx, deps, bundle.ID, in, now.Add(time.Minute))
				if err != nil {
					t.Fatal(err)
				}
				return fetchedKeys, nil
			}
			refreshedAt := now.Add(2 * time.Minute)
			result, err := workloadusecases.RefreshWorkloadTrustBundleJWKS(ctx, deps, bundle.ID, refreshedAt)
			if err != nil || result == nil || !result.Reachable || result.KeyCount != 1 {
				t.Fatalf("refresh=(%+v, %v), want reachable", result, err)
			}
			stored, err := deps.TrustBundleRepo.FindByID(ctx, rows.ID("tenant-a"), bundle.ID)
			if err != nil || stored == nil || edited == nil {
				t.Fatalf("stored=(%+v, %v), edited=%+v", stored, err, edited)
			}
			if tc.wantStored {
				edited.JWKSCached, edited.JWKSCachedAt = fetchedKeys, &refreshedAt
			}
			if !reflect.DeepEqual(stored, edited) {
				t.Fatalf("stored=%+v, want concurrent edits plus only the fetched keys: %+v", stored, edited)
			}
		})
	}
}
