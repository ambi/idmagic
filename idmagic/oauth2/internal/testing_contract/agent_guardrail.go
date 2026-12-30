package testing_contract

import (
	"context"
	"errors"
	"testing"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

// AgentGuardrailFixture は二つのテナントと、最初のテナントの Agent を渡す。
type AgentGuardrailFixture struct {
	Repo     oauthports.AgentGuardrailPolicyRepository
	Context  context.Context
	TenantID string
	Other    string
	AgentID  string
	Now      time.Time
}

// RunAgentGuardrail はバージョンの比較、nil と空の区別、テナント境界を保存先ごとに確かめる。
func RunAgentGuardrail(t *testing.T, f AgentGuardrailFixture) {
	t.Helper()
	ttl := 60
	first := &oauthdomain.AgentGuardrailPolicy{
		TenantID: f.TenantID, AgentID: f.AgentID, UpdatedAt: f.Now,
		AllowedResources: []string{}, MaxTokenTTLSeconds: &ttl,
	}
	if err := f.Repo.Save(f.Context, first, "stale"); !errors.Is(err, oauthports.ErrAgentGuardrailConflict) {
		t.Fatalf("save without a row and a version = %v", err)
	}
	if err := f.Repo.Save(f.Context, first, ""); err != nil {
		t.Fatal(err)
	}
	if err := f.Repo.Save(f.Context, first, ""); !errors.Is(err, oauthports.ErrAgentGuardrailConflict) {
		t.Fatalf("second create = %v", err)
	}
	found, err := f.Repo.Find(f.Context, f.TenantID, f.AgentID)
	if err != nil || found == nil {
		t.Fatalf("find = (%+v, %v)", found, err)
	}
	if found.AllowedResources == nil || len(found.AllowedResources) != 0 || found.AllowedAuthorizationDetailTypes != nil {
		t.Fatalf("nil and empty must round-trip: %+v", found.AgentGuardrailLimits)
	}
	if found.Version() != first.Version() {
		t.Fatalf("version changed across storage: %s != %s", found.Version(), first.Version())
	}

	second := &oauthdomain.AgentGuardrailPolicy{TenantID: f.TenantID, AgentID: f.AgentID, UpdatedAt: f.Now}
	if err := f.Repo.Save(f.Context, second, second.Version()); !errors.Is(err, oauthports.ErrAgentGuardrailConflict) {
		t.Fatalf("stale update = %v", err)
	}
	if err := f.Repo.Save(f.Context, second, first.Version()); err != nil {
		t.Fatal(err)
	}
	// トークンの発行は読み出した制限のすべてで要求を絞るので、すべての制限を読み戻す。
	depth, expiresAt := 3, f.Now.Add(time.Hour)
	full := &oauthdomain.AgentGuardrailPolicy{
		TenantID: f.TenantID, AgentID: f.AgentID, UpdatedAt: f.Now.Add(time.Minute),
		AllowedResources: []string{"https://rs.example/"}, AllowedAuthorizationDetailTypes: []string{spec.ApprovedOperationDetailType},
		IssuanceRate:       &oauthdomain.AgentGuardrailIssuanceRate{MaxIssuances: 10, WindowSeconds: 60},
		MaxTokenTTLSeconds: &ttl, ExpiresAt: &expiresAt, MaxDelegationDepth: &depth, RequireApproval: true,
		OnViolation: oauthdomain.AgentGuardrailOnViolation{
			AllowedResources: oauthdomain.AgentGuardrailDeny, AllowedAuthorizationDetailTypes: oauthdomain.AgentGuardrailRequireApproval,
			IssuanceRate: oauthdomain.AgentGuardrailDeny, ExpiresAt: oauthdomain.AgentGuardrailRequireApproval,
		},
	}
	testing_roundtrip.RequireFullyPopulated(t, *full)
	if err := f.Repo.Save(f.Context, full, second.Version()); err != nil {
		t.Fatalf("save every limit: %v", err)
	}
	if found, err = f.Repo.Find(f.Context, f.TenantID, f.AgentID); err != nil || found == nil {
		t.Fatalf("find every limit = (%+v, %v)", found, err)
	}
	testing_roundtrip.AssertEqual(t, *full, *found)
	testing_invariants.RequireRejected(t, *full,
		func(p *oauthdomain.AgentGuardrailPolicy) error { return f.Repo.Save(f.Context, p, full.Version()) },
		func() (*oauthdomain.AgentGuardrailPolicy, error) {
			return f.Repo.Find(f.Context, f.TenantID, f.AgentID)
		})

	tenantDefault := &oauthdomain.AgentGuardrailPolicy{TenantID: f.TenantID, UpdatedAt: f.Now, RequireApproval: true}
	if err := f.Repo.Save(f.Context, tenantDefault, ""); err != nil {
		t.Fatal(err)
	}
	listed, err := f.Repo.ListEffective(f.Context, f.TenantID, []string{f.AgentID})
	if err != nil || len(listed) != 2 || listed[0].AgentID != "" || listed[1].AgentID != f.AgentID {
		t.Fatalf("effective = (%+v, %v)", listed, err)
	}
	if other, err := f.Repo.ListEffective(f.Context, f.Other, []string{f.AgentID}); err != nil || len(other) != 0 {
		t.Fatalf("tenant isolation = (%+v, %v)", other, err)
	}
	if err := f.Repo.Delete(f.Context, f.TenantID, ""); err != nil {
		t.Fatal(err)
	}
	if listed, err := f.Repo.ListEffective(f.Context, f.TenantID, []string{f.AgentID}); err != nil || len(listed) != 1 {
		t.Fatalf("after delete = (%+v, %v)", listed, err)
	}
}
