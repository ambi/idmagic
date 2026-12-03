package db_postgres_test

import (
	"context"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	approvaldomain "github.com/ambi/idmagic/backend/oauth2/internal/approval/domain"
	oauth2postgres "github.com/ambi/idmagic/backend/oauth2/internal/db_postgres"
	"github.com/ambi/idmagic/backend/shared/spec"
	pgtest "github.com/ambi/idmagic/backend/shared/storage/testing_postgres"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

// sweptStore は、揮発性のストアの期限切れの一括削除を確かめるための操作である。save は期限を受けて記録を作り、
// 読み戻しに使う鍵を返す。present は鍵の記録が残っているかを返し、期限切れの記録を判定できないストアは nil にする。
type sweptStore struct {
	name    string
	purge   func(ctx context.Context, cutoff time.Time, limit int) (int, error)
	save    func(t *testing.T, ctx context.Context, expiresAt time.Time) string
	present func(t *testing.T, ctx context.Context, key string) bool
}

// TestEphemeralSweepDeletesOnlyExpiredRows は、常駐ワーカーの掃除（bootstrap.RunEphemeralSweepOnce）が呼ぶ
// DeleteExpiredBatch が、期限を過ぎた行だけを上限まで消すことを確かめる。メモリのアダプターは掃除の対象外なので、
// PostgreSQL のアダプターだけで確かめる。
func TestEphemeralSweepDeletesOnlyExpiredRows(t *testing.T) {
	db := pgtest.Require(t)
	tenant := seedTenant(t, db)
	user := seedUser(t, db, tenant.ID)
	client := seedClient(t, db, tenant.ID)
	ctx := tenantports.WithTenant(context.Background(), tenant, "", "")
	now := pgtest.Now()

	codes := &oauth2postgres.AuthorizationCodeStore{Pool: db}
	devices := &oauth2postgres.DeviceCodeStore{Pool: db}
	pars := &oauth2postgres.PARStore{Pool: db}
	requests := &oauth2postgres.AuthorizationRequestStore{Pool: db}
	approvals := &oauth2postgres.ApprovalRequestStore{Pool: db}
	grants := &oauth2postgres.TokenExchangeGrantStore{Pool: db}
	for _, s := range []sweptStore{
		{
			"authorization_codes", codes.DeleteExpiredBatch,
			func(t *testing.T, ctx context.Context, expiresAt time.Time) string {
				t.Helper()
				code := "sweep-" + newUUID(t)
				rec := &oauthdomain.AuthorizationCodeRecord{
					Code: code, AuthorizationRequestID: newUUID(t), ClientID: client.ClientID, UserID: user.ID,
					RedirectURI: "https://c/cb", State: spec.AuthCodeRecordIssued, IssuedAt: now, ExpiresAt: expiresAt,
				}
				if err := codes.Save(ctx, rec); err != nil {
					t.Fatalf("save code: %v", err)
				}
				return code
			},
			func(t *testing.T, ctx context.Context, key string) bool {
				t.Helper()
				got, err := codes.Find(ctx, key)
				if err != nil {
					t.Fatalf("find code: %v", err)
				}
				return got != nil
			},
		},
		{
			"device_codes", devices.DeleteExpiredBatch,
			func(t *testing.T, ctx context.Context, expiresAt time.Time) string {
				t.Helper()
				hash := "sweep-" + newUUID(t)
				rec := &oauthdomain.DeviceAuthorization{
					DeviceCodeHash: hash, UserCode: "SW-" + newUUID(t), ClientID: client.ClientID, State: spec.DeviceFlowIssued,
					IntervalSeconds: 5, IssuedAt: now, ExpiresAt: expiresAt,
				}
				if err := devices.Save(ctx, rec); err != nil {
					t.Fatalf("save device: %v", err)
				}
				return hash
			},
			func(t *testing.T, ctx context.Context, key string) bool {
				t.Helper()
				got, err := devices.FindByDeviceCodeHash(ctx, key)
				if err != nil {
					t.Fatalf("find device: %v", err)
				}
				return got != nil
			},
		},
		{
			"par_requests", pars.DeleteExpiredBatch,
			func(t *testing.T, ctx context.Context, expiresAt time.Time) string {
				t.Helper()
				uri := "urn:sweep:" + newUUID(t)
				if err := pars.Save(ctx, &oauthdomain.PARRecord{RequestURI: uri, ClientID: client.ClientID, IssuedAt: now, ExpiresAt: expiresAt}); err != nil {
					t.Fatalf("save par: %v", err)
				}
				return uri
			},
			func(t *testing.T, ctx context.Context, key string) bool {
				t.Helper()
				got, err := pars.Find(ctx, key)
				if err != nil {
					t.Fatalf("find par: %v", err)
				}
				return got != nil
			},
		},
		{
			"authorization_requests", requests.DeleteExpiredBatch,
			func(t *testing.T, ctx context.Context, expiresAt time.Time) string {
				t.Helper()
				id := newUUID(t)
				req := &oauthdomain.AuthorizationRequest{
					ID: id, State: spec.AuthFlowReceived, ClientID: client.ClientID, RedirectURI: "https://c/cb",
					ResponseType: spec.ResponseTypeCode, CreatedAt: now, ExpiresAt: expiresAt,
				}
				if err := requests.Save(ctx, req); err != nil {
					t.Fatalf("save request: %v", err)
				}
				return id
			},
			func(t *testing.T, ctx context.Context, key string) bool {
				t.Helper()
				got, err := requests.Find(ctx, key)
				if err != nil {
					t.Fatalf("find request: %v", err)
				}
				return got != nil
			},
		},
		{
			"approval_requests", approvals.DeleteExpiredBatch,
			func(t *testing.T, ctx context.Context, expiresAt time.Time) string {
				t.Helper()
				id := newUUID(t)
				rec := &approvaldomain.ApprovalRequest{
					ID: id, TenantID: tenant.ID, ClientID: client.ClientID, UserID: user.ID, Scopes: []string{"openid"},
					State: spec.ApprovalPending, AuthReqIDHash: approvaldomain.HashAuthReqID(id), IntervalSeconds: 5,
					RequestedAt: now, ExpiresAt: expiresAt,
				}
				if err := approvals.Save(ctx, rec); err != nil {
					t.Fatalf("save approval: %v", err)
				}
				return id
			},
			func(t *testing.T, ctx context.Context, key string) bool {
				t.Helper()
				got, err := approvals.FindByID(ctx, key)
				if err != nil {
					t.Fatalf("find approval: %v", err)
				}
				return got != nil
			},
		},
		{
			"token_exchange_grants", grants.DeleteExpiredBatch,
			func(t *testing.T, ctx context.Context, expiresAt time.Time) string {
				t.Helper()
				hash := "sweep-" + newUUID(t)
				grant := oauthdomain.TokenExchangeGrant{ClientID: client.ClientID, SubjectTokenID: hash, Resource: "https://rs.example.test", ExpiresAt: expiresAt}
				if err := grants.Save(ctx, hash, grant); err != nil {
					t.Fatalf("save grant: %v", err)
				}
				return hash
			},
			// 期限切れの許可は消えていなくても Claim できないので、残っているかを判定できない。
			nil,
		},
	} {
		t.Run(s.name, func(t *testing.T) {
			expired := s.save(t, ctx, now.Add(-time.Hour))
			s.save(t, ctx, now.Add(-time.Hour))
			live := s.save(t, ctx, now.Add(time.Hour))
			if n, err := s.purge(ctx, now, 1); err != nil || n != 1 {
				t.Fatalf("上限 1 の DeleteExpiredBatch = (%d, %v)、1 件のはず", n, err)
			}
			for range 100 {
				n, err := s.purge(ctx, now, 1000)
				if err != nil {
					t.Fatalf("DeleteExpiredBatch: %v", err)
				}
				if n == 0 {
					break
				}
			}
			if s.present == nil {
				return
			}
			if s.present(t, ctx, expired) {
				t.Fatal("期限を過ぎた行が残る")
			}
			if !s.present(t, ctx, live) {
				t.Fatal("期限内の行が消えた")
			}
		})
	}
}
