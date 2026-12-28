package usecases_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/audit"
	auditports "github.com/ambi/idmagic/idmagic/audit/ports"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	authusecases "github.com/ambi/idmagic/idmagic/authentication/internal/usecases"
)

//spec:covers REQ-AUTHENTICATION-014, EX-AUTHENTICATION-014-01: サインイン履歴に自分のテナントの自分の UserAuthenticated だけが返り、第二要素を使ったサインインが pwd と第二要素の amr を持つ完了後の 1 件として現れることを固定する。
func TestListSignInActivityFiltersBySubTenantAndType(t *testing.T) {
	ctx := context.Background()
	store := audit.NewPostgresModule(pgstore.DB(t)).AuditEventRepo
	base := time.Date(2026, 6, 21, 9, 0, 0, 0, time.UTC)
	alice := pgstore.ID("alice")
	bob := pgstore.ID("bob")
	home, other := pgstore.DefaultTenant, pgstore.ID("other-tenant")

	add := func(rec *auditports.AuditEventRecord) {
		rec.ID = pgstore.ID(rec.ID)
		if err := store.Append(ctx, rec); err != nil {
			t.Fatal(err)
		}
	}
	add(&auditports.AuditEventRecord{
		ID: "1", TenantID: home, Type: "UserAuthenticated", OccurredAt: base,
		Payload: map[string]any{"userId": alice, "amr": []any{"pwd"}},
	})
	add(&auditports.AuditEventRecord{
		ID: "2", TenantID: home, Type: "PasswordChanged", OccurredAt: base.Add(time.Minute),
		Payload: map[string]any{"userId": alice},
	})
	add(&auditports.AuditEventRecord{
		ID: "3", TenantID: home, Type: "UserAuthenticated", OccurredAt: base.Add(2 * time.Minute),
		Payload: map[string]any{"userId": bob, "amr": []any{"pwd"}},
	})
	add(&auditports.AuditEventRecord{
		ID: "4", TenantID: other, Type: "UserAuthenticated", OccurredAt: base.Add(3 * time.Minute),
		Payload: map[string]any{"userId": alice, "amr": []any{"pwd"}},
	})
	add(&auditports.AuditEventRecord{
		ID: "5", TenantID: home, Type: "UserAuthenticated", OccurredAt: base.Add(4 * time.Minute),
		Payload: map[string]any{"userId": alice, "amr": []any{"pwd", "otp"}},
	})

	got, err := authusecases.ListSignInActivity(ctx, store, home, alice, 0)
	if err != nil {
		t.Fatal(err)
	}
	// alice のホームテナントの UserAuthenticated は 2 件 (id 1, 5)。
	if len(got) != 2 {
		t.Fatalf("len(got)=%d, want 2: %#v", len(got), got)
	}
	// 新しい順 (id 5 が先頭)。
	if !got[0].OccurredAt.Equal(base.Add(4 * time.Minute)) {
		t.Fatalf("first occurred_at=%v, want newest", got[0].OccurredAt)
	}
	if len(got[0].AMR) != 2 || got[0].AMR[0] != "pwd" || got[0].AMR[1] != "otp" {
		t.Fatalf("unexpected amr: %#v", got[0].AMR)
	}
}

func TestListSignInActivityClampsLimit(t *testing.T) {
	ctx := context.Background()
	store := audit.NewPostgresModule(pgstore.DB(t)).AuditEventRepo
	base := time.Date(2026, 6, 21, 9, 0, 0, 0, time.UTC)
	alice := pgstore.ID("alice")
	for i := range authusecases.SignInActivityMaxLimit + 20 {
		if err := store.Append(ctx, &auditports.AuditEventRecord{
			ID: pgstore.ID(strconv.Itoa(i)), TenantID: pgstore.DefaultTenant, Type: "UserAuthenticated",
			OccurredAt: base.Add(time.Duration(i) * time.Minute),
			Payload:    map[string]any{"userId": alice, "amr": []any{"pwd"}},
		}); err != nil {
			t.Fatal(err)
		}
	}
	got, err := authusecases.ListSignInActivity(ctx, store, pgstore.DefaultTenant, alice, 1000)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != authusecases.SignInActivityMaxLimit {
		t.Fatalf("len(got)=%d, want %d", len(got), authusecases.SignInActivityMaxLimit)
	}
}

func TestListSignInActivityNilRepo(t *testing.T) {
	got, err := authusecases.ListSignInActivity(context.Background(), nil, "t1", "alice", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("len(got)=%d, want 0", len(got))
	}
}
