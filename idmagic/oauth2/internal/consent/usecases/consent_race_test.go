package usecases

import (
	"context"
	"testing"
	"time"

	consentports "github.com/ambi/idmagic/idmagic/oauth2/consent/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	pgstore "github.com/ambi/idmagic/idmagic/oauth2/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

// consentChangedAfterFind は、操作が同意か付与を読んだ直後に、別の操作を一度だけ確定させる。
type consentChangedAfterFind struct {
	consentports.ConsentRepository
	commit func()
}

func (r *consentChangedAfterFind) fire() {
	if commit := r.commit; commit != nil {
		r.commit = nil
		commit()
	}
}

func (r *consentChangedAfterFind) Find(ctx context.Context, tenantID, sub, clientID string) (*oauthdomain.Consent, error) {
	got, err := r.ConsentRepository.Find(ctx, tenantID, sub, clientID)
	r.fire()
	return got, err
}

func (r *consentChangedAfterFind) FindAgentDelegation(ctx context.Context, tenantID, sub, agentID string) (*oauthdomain.Consent, error) {
	got, err := r.ConsentRepository.FindAgentDelegation(ctx, tenantID, sub, agentID)
	r.fire()
	return got, err
}

// 同意と付与が consents の使用量を一つ使うかは、読んだ時点の状態から決める。その後に別の操作が
// 同じ行を付与または撤回しても、使用量は撤回していない行の件数と一致する。
//
//spec:covers REQ-TENANCY-050, REQ-OAUTH2-032, REQ-OAUTH2-058: 同じ同意か付与への二つの操作が重なっても、consents の使用量が撤回していない行の件数と一致すること。
func TestConsentQuotaMatchesTheHeldRowsAfterConcurrentChanges(t *testing.T) {
	now := time.Date(2026, 11, 13, 9, 0, 0, 0, time.UTC)
	alice, agent := pgstore.ID("alice"), pgstore.ID("agent-1")
	type operation = func(context.Context, ConsentDeps) error
	type subject struct {
		grant, revoke operation
		granted       func(context.Context, consentports.ConsentRepository) (*oauthdomain.Consent, error)
	}
	subjects := map[string]subject{
		"クライアントへの同意": {
			grant: func(ctx context.Context, deps ConsentDeps) error {
				_, err := GrantConsent(ctx, deps, quotaTenantID, ConsentGrant{UserID: alice, ClientID: "client-1", Scopes: []string{"openid"}}, now)
				return err
			},
			revoke: func(ctx context.Context, deps ConsentDeps) error {
				return RevokeConsent(ctx, deps, alice, alice, "client-1", now)
			},
			granted: func(ctx context.Context, repo consentports.ConsentRepository) (*oauthdomain.Consent, error) {
				return repo.Find(ctx, quotaTenantID, alice, "client-1")
			},
		},
		"Agent への代行": {
			grant: func(ctx context.Context, deps ConsentDeps) error {
				_, err := GrantAgentDelegation(ctx, AgentDelegationDeps{ConsentRepo: deps.ConsentRepo, QuotaRepo: deps.QuotaRepo, Agents: activeAgents{}},
					AgentDelegationGrant{Sub: alice, AgentID: agent, Scopes: []string{"documents:read"}}, now)
				return err
			},
			revoke: func(ctx context.Context, deps ConsentDeps) error {
				return RevokeAgentDelegation(ctx, deps, alice, agent, now)
			},
			granted: func(ctx context.Context, repo consentports.ConsentRepository) (*oauthdomain.Consent, error) {
				return repo.FindAgentDelegation(ctx, quotaTenantID, alice, agent)
			},
		},
	}
	for subjectName, s := range subjects {
		for name, tc := range map[string]struct {
			before                []operation
			operation, concurrent operation
			want                  oauthdomain.ConsentState
			// held は、対象の行が占める使用量である。
			held int
		}{
			"初めての付与どうし":    {nil, s.grant, s.grant, oauthdomain.ConsentGranted, 1},
			"撤回した後の付与どうし":  {[]operation{s.grant, s.revoke}, s.grant, s.grant, oauthdomain.ConsentGranted, 1},
			"付与し直す間の撤回":    {[]operation{s.grant}, s.grant, s.revoke, oauthdomain.ConsentGranted, 1},
			"撤回どうし":        {[]operation{s.grant}, s.revoke, s.revoke, oauthdomain.ConsentRevoked, 0},
			"撤回する間の付与のし直し": {[]operation{s.grant}, s.revoke, s.grant, oauthdomain.ConsentRevoked, 0},
		} {
			t.Run(subjectName+"/"+name, func(t *testing.T) {
				ctx := tenantContext(quotaTenantID)
				quotaRepo := tenancy.NewQuotaRepository(pgstore.DB(t))
				stored := pgstore.NewConsentRepository(t)
				pgstore.SeedUsers(t, quotaTenantID, alice)
				pgstore.SeedClients(t, quotaTenantID, "client-1", "client-2")
				pgstore.SeedAgents(t, quotaTenantID, alice, agent)
				deps := ConsentDeps{ConsentRepo: stored, QuotaRepo: quotaRepo}
				// 使用量は 0 より下がらないので、二重の減算が見えるように、別の同意を一つ置く。
				if _, err := GrantConsent(ctx, deps, quotaTenantID, ConsentGrant{UserID: alice, ClientID: "client-2", Scopes: []string{"openid"}}, now); err != nil {
					t.Fatal(err)
				}
				for _, operation := range tc.before {
					if err := operation(ctx, deps); err != nil {
						t.Fatalf("準備: %v", err)
					}
				}
				raced := &consentChangedAfterFind{ConsentRepository: stored, commit: func() {
					if err := tc.concurrent(ctx, deps); err != nil {
						t.Fatalf("割り込んだ操作: %v", err)
					}
				}}
				if err := tc.operation(ctx, ConsentDeps{ConsentRepo: raced, QuotaRepo: quotaRepo}); err != nil {
					t.Fatalf("操作: %v", err)
				}
				if raced.commit != nil {
					t.Fatal("前提が壊れている: 操作が同意を読まなかった")
				}
				got, err := s.granted(ctx, stored)
				if err != nil || got == nil || got.State != tc.want {
					t.Fatalf("保存した値 = (%+v, %v)、%s のはず", got, err, tc.want)
				}
				if usage := consentsUsage(t, quotaRepo); usage != 1+tc.held {
					t.Fatalf("consents の使用量 = %d、%d のはず", usage, 1+tc.held)
				}
			})
		}
	}
}
