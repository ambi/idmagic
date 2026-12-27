package usecases

import (
	"context"
	"errors"
	"testing"
	"time"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"

	accessports "github.com/ambi/idmagic/idmagic/accesscontrol/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauth2memory "github.com/ambi/idmagic/idmagic/oauth2/internal/db_memory"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

func tenantContext() context.Context {
	id := tenancydomain.DefaultTenantID
	return tenantports.WithTenant(context.Background(), &tenancydomain.Tenant{
		ID: id, DisplayName: id, Status: tenancydomain.TenantStatusActive, CreatedAt: time.Now().UTC(),
	}, "https://idp.example/realms/"+id, "/realms/"+id)
}

type fakeMcpResourceServerRepo struct {
	byResource map[string]*oauthdomain.McpResourceServer
}

func newFakeMcpResourceServerRepo(servers ...*oauthdomain.McpResourceServer) *fakeMcpResourceServerRepo {
	r := &fakeMcpResourceServerRepo{byResource: map[string]*oauthdomain.McpResourceServer{}}
	for _, server := range servers {
		r.byResource[server.TenantID+"|"+server.Resource] = server
	}
	return r
}

func (r *fakeMcpResourceServerRepo) ListAll(context.Context, string) ([]*oauthdomain.McpResourceServer, error) {
	return nil, nil
}

func (r *fakeMcpResourceServerRepo) FindByID(context.Context, string, string) (*oauthdomain.McpResourceServer, error) {
	return nil, nil //nolint:nilnil // unused by these resource-indicator tests
}

func (r *fakeMcpResourceServerRepo) FindByResource(_ context.Context, tenantID, resource string) (*oauthdomain.McpResourceServer, error) {
	return r.byResource[tenantID+"|"+resource], nil
}

func (r *fakeMcpResourceServerRepo) ListByClientID(context.Context, string, string) ([]*oauthdomain.McpResourceServer, error) {
	return nil, nil
}

func (r *fakeMcpResourceServerRepo) Save(context.Context, *oauthdomain.McpResourceServer) error {
	return nil
}
func (r *fakeMcpResourceServerRepo) Delete(context.Context, string, string) error { return nil }
func (r *fakeMcpResourceServerRepo) SaveIfUnchanged(context.Context, *oauthdomain.McpResourceServer, time.Time) (bool, error) {
	return false, nil
}

var _ oauthports.McpResourceServerRepository = (*fakeMcpResourceServerRepo)(nil)

func assertOAuthError(t *testing.T, err error, code string) {
	t.Helper()
	var oauthErr *OAuthError
	if !errors.As(err, &oauthErr) || oauthErr.Code != code {
		t.Fatalf("error = %#v, want OAuth code %s", err, code)
	}
}

func seedPaymentType(repo *oauth2memory.AuthorizationDetailTypeRepository) {
	repo.Seed(&oauthdomain.AuthorizationDetailType{
		TenantID: tenancydomain.DefaultTenantID, Type: "payment_initiation", State: oauthdomain.DetailTypeEnabled,
		Schema: oauthdomain.AuthorizationDetailsSchema{Rules: []oauthdomain.AuthorizationDetailFieldRule{
			{Name: "actions", Semantics: oauthdomain.DetailFieldSet, Required: true, Allowed: []string{"initiate", "status"}},
			{Name: "instructedAmount", Semantics: oauthdomain.DetailFieldAtMost, Required: true},
		}},
		DisplayTemplate: "最大 {instructedAmount} まで", CreatedAt: time.Now(), UpdatedAt: time.Now(),
	})
}

func paymentDetail(amount float64, actions ...string) spec.AuthorizationDetail {
	return spec.AuthorizationDetail{
		Type: "payment_initiation", Actions: actions,
		Fields: map[string]any{"instructedAmount": amount},
	}
}

// everyAssignment は、接続先のすべてのスコープをどの主体にも許す割当である。割当で絞る規則は ScopeNarrower の
// テストが確かめるので、ここのテストは絞り込みに左右されない発行の規則だけを見る。
type everyAssignment struct{}

func (everyAssignment) CheckRelation(context.Context, accessports.RelationCheck) (accessports.RelationDecision, error) {
	return accessports.RelationDecision{Permitted: true}, nil
}

func narrowerFor(servers oauthports.McpResourceServerRepository) ScopeNarrower {
	return ScopeNarrower{Servers: servers, Relations: everyAssignment{}, Applications: everyApplication{}}
}

// everyApplication は、どのクライアントにも Application が関連付いている状態を模す。
type everyApplication struct{}

func (everyApplication) HasApplication(context.Context, string, appdomain.ApplicationProtocolType, string) (bool, error) {
	return true, nil
}
