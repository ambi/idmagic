package db_postgres_test

import (
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication/internal/session/db_postgres"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// セッション ID は Cookie、パス、id_token_hint の sid から届く。UUID でなければ存在しない行として扱い、
// uuid 列への照会を失敗させない。
func TestNonUUIDSessionIDsAreMissingRows(t *testing.T) {
	repo := &db_postgres.SessionRepository{Pool: testing_rows.DB(t)}
	ctx := testing_tenant.Default(t.Context())
	now := time.Now().UTC()
	user := testing_rows.ID("user")
	for _, id := range []string{"not-a-uuid", "urn:uuid:" + testing_rows.ID("session")} {
		if found, err := repo.Find(ctx, id, now); err != nil || found != nil {
			t.Errorf("Find(%q) = %v, %v, want a missing row", id, found, err)
		}
		if found, err := repo.FindOwned(ctx, id, user); err != nil || found != nil {
			t.Errorf("FindOwned(%q) = %v, %v, want a missing row", id, found, err)
		}
		if revoked, err := repo.Revoke(ctx, id, spec.SessionEndLogout, now); err != nil || revoked {
			t.Errorf("Revoke(%q) = %v, %v, want no change", id, revoked, err)
		}
		if err := repo.Touch(ctx, id, now); err != nil {
			t.Errorf("Touch(%q) = %v, want no change", id, err)
		}
	}
}
