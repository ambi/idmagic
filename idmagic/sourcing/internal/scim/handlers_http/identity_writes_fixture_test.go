package handlers_http_test

import (
	"testing"

	"github.com/ambi/idmagic/idmagic/idmanagement"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/http/server_http/sourcingdeps"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/sourcing"
	scimports "github.com/ambi/idmagic/idmagic/sourcing/scim/ports"
	"github.com/ambi/idmagic/idmagic/tenancy"
)

func scimIdentityWrites(t *testing.T, refs scimports.ScimRepository, users userports.UserRepository, groups groupports.GroupRepository, emit func(spec.DomainEvent)) scimports.IdentityWrites {
	t.Helper()
	return sourcingdeps.NewWrites(idmanagement.Module{UserRepo: users, GroupRepo: groups},
		idmanagement.LifecycleDeps{QuotaRepo: tenancy.NewQuotaRepository(rows.Isolated(t))}, sourcing.Module{ScimRepo: refs}, emit)
}
