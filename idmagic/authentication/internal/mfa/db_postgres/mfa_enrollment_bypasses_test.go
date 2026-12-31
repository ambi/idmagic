package db_postgres

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement"

	mfadomain "github.com/ambi/idmagic/idmagic/authentication/mfa/domain"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	pgtest "github.com/ambi/idmagic/idmagic/shared/storage/testing_postgres"
	pgfixtures "github.com/ambi/idmagic/idmagic/shared/testing/fixtures_postgres"
)

func TestMfaEnrollmentBypassRepositoryConsumesOnce(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	user := pgfixtures.SeedUser(t, idmanagement.NewPostgresModule(db).UserRepo, tenant.ID)
	repo := &MfaEnrollmentBypassRepository{Pool: db}
	now := pgfixtures.TestClock()
	id, err := spec.NewUUIDv4()
	if err != nil {
		t.Fatal(err)
	}
	bypass := &mfadomain.MfaEnrollmentBypass{
		ID: id, TenantID: tenant.ID, UserID: user.ID, IssuedBy: user.ID,
		IssuedAt: now, ExpiresAt: now.Add(15 * time.Minute),
	}
	if _, err := repo.Issue(context.Background(), bypass); err != nil {
		t.Fatal(err)
	}
	consumed, err := repo.ConsumeActive(context.Background(), tenant.ID, user.ID, now.Add(time.Second))
	if err != nil || consumed == nil || consumed.ConsumedAt == nil {
		t.Fatalf("consume=%#v err=%v", consumed, err)
	}
	again, err := repo.ConsumeActive(context.Background(), tenant.ID, user.ID, now.Add(2*time.Second))
	if err != nil || again != nil {
		t.Fatalf("second consume=%#v err=%v", again, err)
	}
}

// 経路から届く利用者 ID は UUID とは限らない。存在しない利用者と同じく、取り消す対象がないとして扱う。
func TestMfaEnrollmentBypassRepositoryRevokesNothingForMalformedUserID(t *testing.T) {
	db := pgtest.Require(t)
	tenant := pgfixtures.SeedTenant(t, db)
	repo := &MfaEnrollmentBypassRepository{Pool: db}
	for _, userID := range []string{"not-a-uuid", "..", ""} {
		revoked, err := repo.RevokeActive(t.Context(), tenant.ID, userID, pgfixtures.TestClock())
		if err != nil || revoked != nil {
			t.Fatalf("userID=%q revoked=%#v err=%v", userID, revoked, err)
		}
	}
}
