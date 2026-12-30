package main

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	"github.com/ambi/idmagic/idmagic/cmd/internal/bootstrap"
	jobsdomain "github.com/ambi/idmagic/idmagic/jobs/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_crypto"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

type stubFieldMigrator struct{ pending int }

func (stubFieldMigrator) ReencryptBatch(context.Context, string, int, int, []int32) (int, error) {
	return 0, nil
}

func (m stubFieldMigrator) PendingCount(context.Context, string, int) (int, error) {
	return m.pending, nil
}

// wrapFailingCrypto は一つのテナントのラップだけを失敗させる。ほかのテナントの処理が続くことを観測する。
type wrapFailingCrypto struct {
	envelope_crypto.EnvelopeCrypto
	tenantID string
}

func (c wrapFailingCrypto) Wrap(ctx context.Context, tenantID string, dek []byte) ([]byte, string, error) {
	if tenantID == c.tenantID {
		return nil, "", errors.New("provider unavailable")
	}
	return c.EnvelopeCrypto.Wrap(ctx, tenantID, dek)
}

// dataKeyLifecycleWorld は本番と同じ組み立てに、周期を過ぎた due、周期前の fresh、DEK のない empty を置く。
type dataKeyLifecycleWorld struct {
	deps *bootstrap.Dependencies
}

func newDataKeyLifecycleWorld(t *testing.T, failingTenant string) (*dataKeyLifecycleWorld, launch) {
	t.Helper()
	w := &dataKeyLifecycleWorld{}
	in := launch{
		loader: bootstrap.NewConfigLoader(testEnv(t)),
		assemble: func(ctx context.Context, cfg bootstrap.SharedConfig) (*bootstrap.Dependencies, error) {
			deps, err := bootstrap.Assemble(ctx, cfg)
			if err != nil {
				return nil, err
			}
			keepOpenUntilCleanup(t, deps)
			firstRun := w.deps == nil
			w.deps = deps
			// 初期データは最初の実行だけ置き、再実行は同じ状態に対して走らせる。
			if firstRun {
				now := time.Now().UTC()
				for _, id := range []string{rows.ID("due"), rows.ID("due-too"), rows.ID("fresh"), rows.ID("empty")} {
					tenant := &tenancydomain.Tenant{ID: id, Realm: id, DisplayName: id, Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}
					if err := testing_tenant.Put(ctx, deps.Tenancy.TenantRepo, tenant); err != nil {
						t.Fatal(err)
					}
				}
				aged := now.Add(-100 * 24 * time.Hour)
				for id, at := range map[string]time.Time{rows.ID("due"): aged, rows.ID("due-too"): aged, rows.ID("fresh"): now} {
					if _, err := deps.DataKeys.BootstrapTenantDataKey(ctx, id, at); err != nil {
						t.Fatal(err)
					}
				}
			}
			deps.DataKeys.Migrators.Register("fixture", stubFieldMigrator{})
			if failingTenant != "" {
				deps.DataKeys.Crypto = wrapFailingCrypto{EnvelopeCrypto: deps.DataKeys.Crypto, tenantID: failingTenant}
			}
			return deps, nil
		},
	}
	return w, in
}

func (w *dataKeyLifecycleWorld) activeVersion(t *testing.T, tenantID string) int {
	t.Helper()
	key, err := w.deps.DataKeys.Repository.FindActive(context.Background(), tenantID)
	if err != nil {
		t.Fatalf("%s: %v", tenantID, err)
	}
	return key.Version
}

func (w *dataKeyLifecycleWorld) rotatedAudits(t *testing.T, tenantID string) int {
	t.Helper()
	records, err := w.deps.Audit.AuditEventRepo.List(context.Background(), auditports.AuditEventQuery{TenantID: tenantID, Type: "DataEncryptionKeyRotated"})
	if err != nil {
		t.Fatal(err)
	}
	return len(records)
}

func (w *dataKeyLifecycleWorld) reencryptionMigrators(t *testing.T, tenantID string) []string {
	t.Helper()
	jobs, err := w.deps.Jobs.Repo.ListByTenantAndKinds(context.Background(), tenantID, []jobsdomain.JobKind{jobsdomain.KindDataKeyReencryption}, 10)
	if err != nil {
		t.Fatal(err)
	}
	migrators := make([]string, 0, len(jobs))
	for _, job := range jobs {
		var params struct {
			Migrator string `json:"migrator"`
		}
		if err := json.Unmarshal(job.Params, &params); err != nil {
			t.Fatal(err)
		}
		migrators = append(migrators, params.Migrator)
	}
	slices.Sort(migrators)
	return migrators
}

//spec:covers REQ-DATAKEYS-007, REQ-DATAKEYS-002: 周期を過ぎたテナントだけバージョンが増え、再暗号化のジョブと監査が残り、DEK のないテナントには作らず、再実行では増えない。
func TestDataKeyLifecycleRotatesOnlyDueTenants(t *testing.T) {
	w, in := newDataKeyLifecycleWorld(t, "")
	if err := run(t.Context(), []string{"data-key-lifecycle", "--cadence-days=90"}, in); err != nil {
		t.Fatal(err)
	}

	if got := w.activeVersion(t, rows.ID("due")); got != 2 {
		t.Fatalf("due active version = %d, want 2", got)
	}
	if got := w.activeVersion(t, rows.ID("fresh")); got != 1 {
		t.Fatalf("fresh active version = %d, want 1", got)
	}
	if _, err := w.deps.DataKeys.Repository.FindActive(t.Context(), rows.ID("empty")); err == nil {
		t.Fatal("a DEK was created for the tenant without one")
	}
	if got := w.reencryptionMigrators(t, rows.ID("due")); !slices.Equal(got, []string{"fixture", "http_idempotency_response", "identity_provider_client_secret", "mfa_totp_secret"}) {
		t.Fatalf("due reencryption migrators = %v, want the fixture and every production migrator", got)
	}
	if got := w.reencryptionMigrators(t, rows.ID("fresh")); len(got) != 0 {
		t.Fatalf("fresh reencryption migrators = %v, want none", got)
	}
	if got := w.rotatedAudits(t, rows.ID("due")); got != 1 {
		t.Fatalf("due rotated audits = %d, want 1", got)
	}
	if got := w.rotatedAudits(t, rows.ID("fresh")); got != 0 {
		t.Fatalf("fresh rotated audits = %d, want 0", got)
	}

	if err := runDataKeyLifecycle(t.Context(), w.deps, dataKeyLifecycleConfig{cadence: 90 * 24 * time.Hour}, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	if got := w.activeVersion(t, rows.ID("due")); got != 2 {
		t.Fatalf("rerun rotated again: active version = %d", got)
	}
}

//spec:covers REQ-DATAKEYS-007: 一つのテナントの失敗でも残りのテナントを処理し、バッチは失敗で終わる。
func TestDataKeyLifecycleContinuesPastFailingTenant(t *testing.T) {
	w, in := newDataKeyLifecycleWorld(t, rows.ID("due"))
	err := run(t.Context(), []string{"data-key-lifecycle"}, in)
	if err == nil || !strings.Contains(err.Error(), rows.ID("due")) {
		t.Fatalf("error = %v, want one naming the failing tenant", err)
	}
	if got := w.activeVersion(t, rows.ID("due")); got != 1 {
		t.Fatalf("failing tenant active version = %d, want 1", got)
	}
	if got := w.activeVersion(t, rows.ID("due-too")); got != 2 {
		t.Fatalf("other tenant active version = %d, want 2", got)
	}
}

//spec:covers REQ-DATAKEYS-007: 周期に正の整数の日数以外を指定すると、依存を組み立てる前に終了する。正しい指定では組み立てが呼ばれることを対照にする。
func TestDataKeyLifecycleRefusesInvalidCadenceBeforeAssembling(t *testing.T) {
	for _, flags := range [][]string{{"--cadence-days=0"}, {"--cadence-days=-1"}, {"--cadence-days=x"}, {"extra"}} {
		in, calls := countedLaunch(nil)
		if err := run(t.Context(), append([]string{"data-key-lifecycle"}, flags...), in); err == nil || errors.Is(err, errAssembled) {
			t.Errorf("%v: error = %v, want a configuration error", flags, err)
		}
		if *calls != 0 {
			t.Errorf("%v: assembled %d time(s)", flags, *calls)
		}
	}
	in, calls := countedLaunch(nil)
	if err := run(t.Context(), []string{"data-key-lifecycle", "--cadence-days=1"}, in); !errors.Is(err, errAssembled) || *calls != 1 {
		t.Fatalf("valid config: error = %v, calls = %d", err, *calls)
	}
}
