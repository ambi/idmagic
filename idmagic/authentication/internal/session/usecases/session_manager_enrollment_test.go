package usecases

import (
	"context"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

func TestSessionManagerEnrollmentUsesSameSessionAndCompletesMfa(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	now := time.Date(2026, 7, 15, 9, 0, 0, 0, time.UTC)
	store := newSessionStore(t)
	manager := NewSessionManager(store)
	manager.Now = func() time.Time { return now }
	created, err := manager.Create(ctx, pgstore.ID("user"), []string{"pwd"}, now)
	if err != nil {
		t.Fatal(err)
	}
	deadline := now.Add(10 * time.Minute)
	pending, err := manager.RequireEnrollment(ctx, created.SessionID, deadline, pgstore.ID("bypass"))
	if err != nil {
		t.Fatal(err)
	}
	if pending.SessionID != created.SessionID || pending.PendingPurpose != authdomain.LoginPendingEnrollment || !pending.AuthenticationPending {
		t.Fatalf("pending = %#v", pending)
	}
	completed, err := manager.CompleteFactor(ctx, created.SessionID, []string{"otp"})
	if err != nil {
		t.Fatal(err)
	}
	if completed.SessionID != created.SessionID || completed.AuthenticationPending || completed.ACR != authusecases.ACRMFA {
		t.Fatalf("completed = %#v", completed)
	}
}
