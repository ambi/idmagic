package db_postgres_test

import (
	"context"
	"testing"
	"time"

	approvaldomain "github.com/ambi/idmagic/idmagic/oauth2/internal/approval/domain"
	consentpg "github.com/ambi/idmagic/idmagic/oauth2/internal/consent/db_postgres"
	oauthpg "github.com/ambi/idmagic/idmagic/oauth2/internal/db_postgres"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// ID は URL のパスからそのまま届く。uuid 列へ渡すと PostgreSQL が失敗し、API は 404 ではなく 500 を返す。
func TestNonUUIDIdentifiersAreMissingRows(t *testing.T) {
	db := pgtest.Require(t)
	tenant := seedTenant(t, db).ID
	ctx := tenantports.WithTenant(t.Context(), &tenancydomain.Tenant{ID: tenant}, "", "")
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	servers := &oauthpg.McpResourceServerRepository{Pool: db}
	approvals := &oauthpg.ApprovalRequestStore{Pool: db}
	policies := &oauthpg.CrossAppAccessPolicyRepository{Pool: db}
	consents := &consentpg.ConsentRepository{Pool: db}

	for name, call := range map[string]func(ctx context.Context, id string) (found bool, err error){
		"MCP サーバーの照会": func(ctx context.Context, id string) (bool, error) {
			row, err := servers.FindByID(ctx, tenant, id)
			return row != nil, err
		},
		"MCP サーバーの削除": func(ctx context.Context, id string) (bool, error) { return false, servers.Delete(ctx, tenant, id) },
		"承認要求の照会": func(ctx context.Context, id string) (bool, error) {
			row, err := approvals.FindByID(ctx, id)
			return row != nil, err
		},
		"承認要求の判断": func(ctx context.Context, id string) (bool, error) {
			row, err := approvals.Decide(ctx, id, tenant, spec.ApprovalEventApprove, now)
			return row != nil, err
		},
		"承認の使用権": func(ctx context.Context, id string) (bool, error) {
			row, claimed, err := approvals.ClaimUse(ctx, id, approvaldomain.ApprovalUse{}, now)
			return row != nil || claimed, err
		},
		"発行ポリシーの照会": func(ctx context.Context, id string) (bool, error) {
			row, err := policies.FindIssuePolicy(ctx, tenant, id)
			return row != nil, err
		},
		"発行ポリシーの削除": func(ctx context.Context, id string) (bool, error) {
			return false, policies.DeleteIssuePolicy(ctx, tenant, id)
		},
		"償還ポリシーの照会": func(ctx context.Context, id string) (bool, error) {
			row, err := policies.FindRedeemPolicy(ctx, tenant, id)
			return row != nil, err
		},
		"償還ポリシーの削除": func(ctx context.Context, id string) (bool, error) {
			return false, policies.DeleteRedeemPolicy(ctx, tenant, id)
		},
		"同意の照会": func(ctx context.Context, id string) (bool, error) {
			row, err := consents.Find(ctx, tenant, id, "client")
			return row != nil, err
		},
		"同意の撤回": func(ctx context.Context, id string) (bool, error) {
			return false, consents.Revoke(ctx, tenant, id, "client", now)
		},
	} {
		t.Run(name, func(t *testing.T) {
			for _, id := range []string{"not-a-uuid", "urn:uuid:" + tenant} {
				if found, err := call(ctx, id); err != nil || found {
					t.Errorf("%s: found=%v err=%v, want 存在しない行", id, found, err)
				}
			}
		})
	}
}
