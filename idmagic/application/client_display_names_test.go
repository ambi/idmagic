package application_test

import (
	"context"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	"github.com/ambi/idmagic/idmagic/application"
	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
)

// fixedClientNames は、テナントとクライアント ID ごとに決めた client_name を返す ClientNames の
// 代役である。名前の出所は OAuth2 のクライアントの記録で、その変換は組み立て地点が持つ。
// 置いていないクライアントには名前がないと答える。
type fixedClientNames map[string]*string

func (n fixedClientNames) FindClientName(_ context.Context, tenantID, clientID string) (*string, error) {
	return n[tenantID+"/"+clientID], nil
}

func TestClientDisplayNameResolverFallbackOrder(t *testing.T) {
	ctx := context.Background()
	apps := linkedModule(t, "client-catalog").Repo
	now := time.Now().UTC()

	named := "Admin Console"
	// client_name が空白のみのクライアントは Application カタログ名へフォールバックする。
	blank := "   "
	clients := fixedClientNames{
		tenancydomain.DefaultTenantID + "/client-named":   &named,
		tenancydomain.DefaultTenantID + "/client-catalog": &blank,
	}
	if err := apps.Create(ctx, &appdomain.Application{
		TenantID: tenancydomain.DefaultTenantID, ID: rows.ID("app-1"), Name: "Catalog App",
		Kind: appdomain.ApplicationFederated, Status: appdomain.ApplicationActive,
		Protocol:  &appdomain.ApplicationProtocol{Type: appdomain.ApplicationProtocolOIDC, ClientID: "client-catalog"},
		CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}

	r := &application.ClientDisplayNameResolver{ClientRepo: clients, ApplicationRepo: apps}

	cases := []struct {
		name     string
		clientID string
		want     string
	}{
		{"client_name を優先", "client-named", "Admin Console"},
		{"client_name が無ければカタログ名", "client-catalog", "Catalog App"},
		{"どちらも無ければ client_id", "00000000-0000-4000-8000-000000000099", "00000000-0000-4000-8000-000000000099"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := r.Resolve(ctx, tenancydomain.DefaultTenantID, tc.clientID); got != tc.want {
				t.Fatalf("Resolve(%q) = %q, want %q", tc.clientID, got, tc.want)
			}
		})
	}

	all := r.ResolveAll(ctx, tenancydomain.DefaultTenantID, []string{"client-named", "client-catalog", "client-named"})
	if all["client-named"] != "Admin Console" || all["client-catalog"] != "Catalog App" {
		t.Fatalf("ResolveAll mismatch: %v", all)
	}
	if len(all) != 2 {
		t.Fatalf("ResolveAll should dedupe: got %d entries", len(all))
	}
}

func TestClientDisplayNameResolverNilSafe(t *testing.T) {
	var r *application.ClientDisplayNameResolver
	if got := r.Resolve(context.Background(), tenancydomain.DefaultTenantID, "abc"); got != "abc" {
		t.Fatalf("nil resolver must fall back to client_id, got %q", got)
	}
}
