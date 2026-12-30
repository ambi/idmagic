package testing_contract

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
)

// AttributeWriteAuthorityRoundTrip は、両方の保存先に同じ分類の保存契約を適用する。
func AttributeWriteAuthorityRoundTrip(t *testing.T, repo userports.TenantUserAttributeSchemaRepository, tenantID string) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()
	schema := &userdomain.TenantUserAttributeSchema{
		TenantID: tenantID, CreatedAt: now, UpdatedAt: now,
		Attributes: []userdomain.UserAttributeDef{
			{Key: "approval", Type: idmdomain.AttributeTypeString, Visibility: idmdomain.AttrVisibilityAdminReadable, WriteAuthority: userdomain.AttributeAuthorityLocal},
			{Key: "legacy", Type: idmdomain.AttributeTypeString, Visibility: idmdomain.AttrVisibilityAdminReadable},
		},
	}
	if err := testing_put.UserAttributeSchema(ctx, repo, schema); err != nil {
		t.Fatal(err)
	}
	stored, err := repo.FindByTenant(ctx, tenantID)
	if err != nil || stored == nil {
		t.Fatalf("reloaded schema=%+v err=%v", stored, err)
	}
	if got := stored.Attributes; got[0].WriteAuthority.Effective() != userdomain.AttributeAuthorityLocal ||
		got[1].WriteAuthority.Effective() != userdomain.AttributeAuthorityUpstream {
		t.Fatalf("persisted authority changed: %+v", got)
	}
	stored.Attributes[0].WriteAuthority = userdomain.AttributeAuthorityUpstream
	stored, err = repo.FindByTenant(ctx, tenantID)
	if err != nil || stored.Attributes[0].WriteAuthority != userdomain.AttributeAuthorityLocal {
		t.Fatalf("returned schema aliases stored authority: %+v, %v", stored, err)
	}
}
