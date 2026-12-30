package main

import (
	"context"
	"fmt"
	"io"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	"github.com/ambi/idmagic/idmagic/cmd/internal/bootstrap"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/envelope_cleartext/cleartexttest"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	fixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	"github.com/jackc/pgx/v5/pgxpool"
)

const day = 24 * time.Hour

// retentionRow は、掃除の一つの手順が消す行と残す行の組である。exists は行が残っているかを返す。
type retentionRow struct {
	step          string
	expired, kept string
	exists        existsFunc
}

type existsFunc func(ctx context.Context, t *testing.T, id string) bool

// retentionWorld は、本番と同じ組み立てを PostgreSQL の上に作り、組み立ての直後に、掃除の各手順が
// 消す期限切れの行と残す期限内の行を一つのテナントへ置く。掃除は run が time.Now で起動するので、
// 期限は保持期間の境界から日の単位で離す。境界の値は各モジュールのテストが確かめる。
type retentionWorld struct {
	t         *testing.T
	db        *pgxpool.Pool
	cfg       bootstrap.SharedConfig
	deps      *bootstrap.Dependencies
	tenantID  string
	tenantCtx context.Context
	rows      []retentionRow
	// 掃除で消える User と、使用量を占め続ける User。
	purgedUser, member string
}

func newRetentionWorld(t *testing.T) (*retentionWorld, launch) {
	t.Helper()
	resetTables(t)
	db := pgtest.Require(t)
	w := &retentionWorld{t: t, db: db}
	env := map[string]string{"DATABASE_URL": db.Config().ConnString(), "KEY_PROVIDER": "local", "DATA_KEY_PROVIDER": "static", "DATA_MASTER_KEYSET_FILE": cleartexttest.KeysetFile(t)}
	in := launch{
		loader: bootstrap.NewConfigLoader(func(key string) string { return env[key] }),
		assemble: func(ctx context.Context, cfg bootstrap.SharedConfig) (*bootstrap.Dependencies, error) {
			deps, err := bootstrap.Assemble(ctx, cfg)
			if err != nil {
				return nil, err
			}
			w.cfg, w.deps = cfg, deps
			w.seed(ctx, time.Now().UTC())
			return deps, nil
		},
	}
	return w, in
}

func (w *retentionWorld) exec(ctx context.Context, sql string, args ...any) {
	w.t.Helper()
	if _, err := w.db.Exec(ctx, sql, args...); err != nil {
		w.t.Fatalf("%s: %v", sql, err)
	}
}

// rowExists は、table に column が id の行があるかを返す観測を作る。
func (w *retentionWorld) rowExists(table, column string) existsFunc {
	return func(ctx context.Context, t *testing.T, id string) bool {
		t.Helper()
		var exists bool
		query := fmt.Sprintf("SELECT EXISTS (SELECT 1 FROM %s WHERE %s = $1)", table, column)
		if err := w.db.QueryRow(ctx, query, id).Scan(&exists); err != nil {
			t.Fatal(err)
		}
		return exists
	}
}

func (w *retentionWorld) add(step string, exists existsFunc, expired, kept string) {
	w.rows = append(w.rows, retentionRow{step: step, expired: expired, kept: kept, exists: exists})
}

func (w *retentionWorld) saveUser(ctx context.Context, lifecycle userdomain.UserLifecycle, now time.Time) string {
	w.t.Helper()
	id := fixtures.NewUUID(w.t)
	if err := testing_put.User(ctx, w.deps.IdManagement.UserRepo, &userdomain.User{
		ID: id, TenantID: w.tenantID, PreferredUsername: "user-" + id, PasswordHash: "hash", Roles: []string{},
		Lifecycle: lifecycle, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		w.t.Fatal(err)
	}
	return id
}

func (w *retentionWorld) seed(ctx context.Context, now time.Time) {
	t := w.t
	t.Helper()
	uuid := func() string { return fixtures.NewUUID(t) }
	tenant := &tenancydomain.Tenant{ID: uuid(), Realm: "retention", DisplayName: "retention", Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now}
	if err := testing_tenant.Put(ctx, w.deps.Tenancy.TenantRepo, tenant); err != nil {
		t.Fatal(err)
	}
	w.tenantID = tenant.ID
	w.tenantCtx = tenantports.WithTenant(ctx, tenant, "", "")

	// HTTP の冪等性の受付記録は、期限に達したら消す。
	expired, kept := uuid(), uuid()
	for id, expiresAt := range map[string]time.Time{expired: now.Add(-time.Hour), kept: now.Add(time.Hour)} {
		w.exec(ctx, `INSERT INTO http_idempotency_records (id, tenant_id, principal_id, key_hash, fingerprint, created_at, expires_at)
			VALUES ($1, $2, 'admin', $3, 'fingerprint', $4, $5)`, id, w.tenantID, id, expiresAt.Add(-day), expiresAt)
	}
	w.add("idempotency", w.rowExists("http_idempotency_records", "id"), expired, kept)

	// パスワード変更の確認の配送状態は、期限に達したら消す。
	connector := uuid()
	w.exec(ctx, `INSERT INTO directory_connectors (id, tenant_id, display_name, status, created_at, revision)
		VALUES ($1, $2, 'directory', 'disabled', $3, 1)`, connector, w.tenantID, now)
	expired, kept = uuid(), uuid()
	for id, expiresAt := range map[string]time.Time{expired: now.Add(-time.Hour), kept: now.Add(time.Hour)} {
		w.exec(ctx, `INSERT INTO directory_password_challenges (id, tenant_id, connector_id, connector_revision, key_id, expires_at, encrypted_request)
			VALUES ($1, $2, $3, 1, 'key', $4, '')`, id, w.tenantID, connector, expiresAt)
	}
	w.add("password challenges", w.rowExists("directory_password_challenges", "id"), expired, kept)

	// 管理操作の監査の記録は 365 日残す。
	expired, kept = uuid(), uuid()
	for id, age := range map[string]time.Duration{expired: 366 * day, kept: 364 * day} {
		if err := w.deps.Audit.AuditEventRepo.Append(ctx, &auditports.AuditEventRecord{
			ID: id, TenantID: w.tenantID, Type: "UserUpdated", OccurredAt: now.Add(-age),
			Payload: map[string]any{"tenantId": w.tenantID},
		}); err != nil {
			t.Fatal(err)
		}
	}
	w.add("audit events", func(ctx context.Context, t *testing.T, id string) bool {
		t.Helper()
		record, err := w.deps.Audit.AuditEventRepo.FindByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return record != nil
	}, expired, kept)

	// 認証イベントの集計は 90 日残す。
	expired, kept = uuid(), uuid()
	for key, age := range map[string]time.Duration{expired: 91 * day, kept: day} {
		w.exec(ctx, `INSERT INTO authentication_event_buckets (tenant_id, kind, key_hash, window_start, count, first_seen, last_seen)
			VALUES ($1, 'failure', $2, $3, 1, $3, $3)`, w.tenantID, key, now.Add(-age))
	}
	w.add("authentication event buckets", w.rowExists("authentication_event_buckets", "key_hash"), expired, kept)

	w.member = w.saveUser(ctx, userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, now)

	// ログインセッションは、期限から 90 日たったら消す。期限内のセッションは使用量を占める。
	expired, kept = uuid(), uuid()
	for id, expiresAt := range map[string]time.Time{expired: now.Add(-91 * day), kept: now.Add(time.Hour)} {
		w.exec(ctx, `INSERT INTO authentication_sessions (id, tenant_id, user_id, auth_time, amr, acr, expires_at)
			VALUES ($1, $2, $3, $4, '{pwd}', 'urn:idmagic:acr:pwd', $5)`, id, w.tenantID, w.member, now.Unix(), expiresAt)
	}
	w.add("login sessions", w.rowExists("authentication_sessions", "id"), expired, kept)

	// 既知の端末は、最後に見てから 365 日で消す。
	expired, kept = uuid(), uuid()
	for hash, age := range map[string]time.Duration{expired: 366 * day, kept: day} {
		w.exec(ctx, `INSERT INTO known_sign_in_devices (user_id, device_hash, first_seen_at, last_seen_at)
			VALUES ($1, $2, $3, $3)`, w.member, hash, now.Add(-age))
	}
	w.add("known sign-in devices", w.rowExists("known_sign_in_devices", "device_hash"), expired, kept)

	// 見慣れたサインインの性質は、最後に見てから 90 日で消す。
	expired, kept = uuid(), uuid()
	for hash, age := range map[string]time.Duration{expired: 91 * day, kept: day} {
		w.exec(ctx, `INSERT INTO familiar_sign_in_properties (tenant_id, user_id, kind, value_hash, first_seen_at, last_seen_at)
			VALUES ($1, $2, 'device', $3, $4, $4)`, w.tenantID, w.member, hash, now.Add(-age))
	}
	// 管理者が確認するリスクのあるサインインは、サインインから 90 日で消す。
	riskyExpired, riskyKept := uuid(), uuid()
	for id, age := range map[string]time.Duration{riskyExpired: 91 * day, riskyKept: 89 * day} {
		w.exec(ctx, `INSERT INTO risky_sign_ins (id, tenant_id, user_id, session_id, detected_at, risk_level, risk_signals, ip, user_agent, device_hash, network_hash)
			VALUES ($1, $2, $3, $1, $4, 'medium', '{}', '', '', '', '')`, id, w.tenantID, w.member, now.Add(-age))
	}
	w.add("risky sign-ins", w.rowExists("risky_sign_ins", "id"), riskyExpired, riskyKept)
	w.add("familiar sign-in properties", w.rowExists("familiar_sign_in_properties", "value_hash"), expired, kept)

	// CSV の成果物は、作成から 30 日で消す。
	refs := map[time.Duration]string{}
	for _, age := range []time.Duration{31 * day, day} {
		artifact, err := w.deps.IdManagement.CSVArtifacts.PutCSVArtifact(ctx, w.tenantID, now.Add(-age), func(out io.Writer) error {
			_, err := io.WriteString(out, "preferred_username\nalice\n")
			return err
		})
		if err != nil {
			t.Fatal(err)
		}
		refs[age] = artifact.Ref
	}
	w.add("csv artifacts", w.rowExists("csv_artifacts", "id"), refs[31*day], refs[day])

	// 確認していないエージェントの観測は、最後の報告から 180 日で消す。
	expired, kept = uuid(), uuid()
	for id, age := range map[string]time.Duration{expired: 181 * day, kept: day} {
		w.exec(ctx, `INSERT INTO agent_observations (id, tenant_id, issuer, subject, observed_at, source_token_id)
			VALUES ($1, $2, 'https://issuer.example', $3, $4, 'token')`, id, w.tenantID, id, now.Add(-age))
	}
	w.add("agent observations", w.rowExists("agent_observations", "id"), expired, kept)

	// 監査のエクスポートの成果物は、期限に達したら消す。
	expired, kept = uuid(), uuid()
	for id, expiresAt := range map[string]time.Time{expired: now.Add(-time.Hour), kept: now.Add(time.Hour)} {
		job := uuid()
		w.exec(ctx, `INSERT INTO jobs (id, tenant_id, kind, lane, status, params, max_attempts, run_at)
			VALUES ($1, $2, 'audit_export', 'bulk', 'succeeded', '{}', 1, $3)`, job, w.tenantID, now.Add(-day))
		w.exec(ctx, `INSERT INTO audit_export_artifacts (id, job_id, tenant_id, events, byte_size, sha256, expires_at, published)
			VALUES ($1, $2, $3, 0, 0, '', $4, TRUE)`, id, job, w.tenantID, expiresAt)
	}
	w.add("audit export artifacts", w.rowExists("audit_export_artifacts", "id"), expired, kept)

	// Shared Signals の終えた配送は、作成から 30 日で消す。
	stream := uuid()
	w.exec(ctx, `INSERT INTO ssf_streams (id, tenant_id, direction, event_types) VALUES ($1, $2, 'transmit', '[]')`, stream, w.tenantID)
	expired, kept = uuid(), uuid()
	for id, age := range map[string]time.Duration{expired: 31 * day, kept: day} {
		w.exec(ctx, `INSERT INTO security_event_deliveries (id, tenant_id, stream_id, set_jti, set_payload, status, created_at, delivered_at)
			VALUES ($1, $2, $3, $4, '{}', 'delivered', $5, $5)`, id, w.tenantID, stream, id, now.Add(-age))
	}
	w.add("security event deliveries", w.rowExists("security_event_deliveries", "id"), expired, kept)

	// 削除予約の User は、猶予期間の 30 日を過ぎたら完全に削除する。
	since := now.Add(-31 * day)
	w.purgedUser = w.saveUser(ctx, userdomain.UserLifecycle{Status: idmdomain.UserStatusPendingDeletion, StatusChangedAt: &since}, now)

	// 使用量の再集計が実際の件数へ戻すように、User と有効なセッションの使用量を実際より多くする。
	for _, resource := range []string{tenancydomain.ResourceUsers, tenancydomain.ResourceActiveSessions} {
		if err := w.deps.Tenancy.QuotaRepo.CheckAndIncrement(ctx, w.tenantID, resource, 5); err != nil {
			t.Fatal(err)
		}
	}

	for _, row := range w.rows {
		if !row.exists(ctx, t, row.expired) || !row.exists(ctx, t, row.kept) {
			t.Fatalf("%s: seeded rows are not visible before the sweep", row.step)
		}
	}
}

// 保持期間の境界と各削除の振る舞いは、各モジュールのテストが確かめる。ここでは、k8s の CronJob が
// 起動するのと同じ run と PostgreSQL の組み立てから、掃除の各手順が呼ばれ、期限切れの行を消し、
// 期限内の行を残し、使用量を実際の件数へ戻すことを確かめる。どの手順の呼び出しを消しても失敗する。
func TestRetentionSweepPurgesEveryStepThroughThePostgresAssembly(t *testing.T) {
	w, in := newRetentionWorld(t)
	if err := run(t.Context(), []string{"retention-sweep"}, in); err != nil {
		t.Fatal(err)
	}
	if w.deps == nil {
		t.Fatal("the sweep did not assemble dependencies")
	}
	// run は終わるときに組み立てを閉じるので、同じ設定で組み立て直した依存から観測する。
	observer, err := bootstrap.Assemble(t.Context(), w.cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(observer.Close)
	w.deps = observer

	for _, row := range w.rows {
		t.Run(row.step, func(t *testing.T) {
			if row.exists(t.Context(), t, row.expired) {
				t.Errorf("expired row %s was kept", row.expired)
			}
			if !row.exists(t.Context(), t, row.kept) {
				t.Errorf("row %s within its retention period was deleted", row.kept)
			}
		})
	}

	t.Run("users past the grace period", func(t *testing.T) {
		purged, err := w.deps.IdManagement.UserRepo.FindBySubIncludingDeleted(w.tenantCtx, w.purgedUser)
		if err != nil || purged == nil || !purged.IsDeleted() {
			t.Errorf("user past the grace period = %+v, err = %v, want deleted", purged, err)
		}
		member, err := w.deps.IdManagement.UserRepo.FindBySub(w.tenantCtx, w.member)
		if err != nil || member == nil || member.IsDeleted() {
			t.Errorf("active user = %+v, err = %v, want kept", member, err)
		}
	})

	usage, err := w.deps.Tenancy.QuotaRepo.GetUsage(t.Context(), w.tenantID)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("user usage recount", func(t *testing.T) {
		if usage.Users != 1 {
			t.Errorf("users usage = %d, want 1 for the remaining active user", usage.Users)
		}
	})
	t.Run("active session usage recount", func(t *testing.T) {
		if usage.ActiveSessions != 1 {
			t.Errorf("active sessions usage = %d, want 1 for the live session", usage.ActiveSessions)
		}
	})
	t.Run("soft quota reconciliation", func(t *testing.T) {
		retained, err := w.deps.Audit.AuditEventRepo.Count(t.Context(), auditports.AuditEventQuery{TenantID: w.tenantID})
		if err != nil {
			t.Fatal(err)
		}
		if retained == 0 || int64(usage.AuditEventsRetained) != retained {
			t.Errorf("audit events retained usage = %d, want the %d retained records", usage.AuditEventsRetained, retained)
		}
	})
}
