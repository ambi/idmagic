package usecases_test

import (
	"context"
	"slices"
	"testing"
	"time"

	mfausecases "github.com/ambi/idmagic/idmagic/authentication/internal/mfa/usecases"
	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	"github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

//spec:covers REQ-AUTHENTICATION-018: 登録の許可の再発行を保存できなければ、いま使える許可を終わらせず、イベントも発行せず、やり直しで古い許可だけが終わること。
func TestEnrollmentBypassIsReplacedOrKept(t *testing.T) {
	issuedAt := time.Date(2026, 7, 20, 9, 0, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		at    time.Time
		ended string
	}{
		"使える許可を取り消す":   {issuedAt.Add(time.Minute), "MfaEnrollmentBypassRevoked"},
		"期限の過ぎた許可を閉じる": {issuedAt.Add(time.Hour), "MfaEnrollmentBypassExpired"},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := testing_tenant.Default(context.Background())
			deps, _, events := newAuthenticatorResetDeps(t)
			alice := pgstore.ID("user-alice")
			issue := func(at time.Time) (string, error) {
				bypass, err := mfausecases.IssueMfaEnrollmentBypass(ctx, deps.MfaEnrollmentDeps, pgstore.ID("admin-1"), alice, 10*time.Minute, at)
				if err != nil {
					return "", err
				}
				return bypass.ID, nil
			}
			assertActive := func(want string) {
				t.Helper()
				active, err := deps.BypassRepo.FindActive(ctx, pgstore.DefaultTenant, alice, issuedAt)
				if err != nil || active == nil || active.ID != want {
					t.Fatalf("active=%+v err=%v, want %s", active, err, want)
				}
			}
			first, err := issue(issuedAt)
			if err != nil {
				t.Fatal(err)
			}
			*events = nil

			restore := testing_rows.RefuseWrites(t, pgstore.DB(t), "INSERT", "mfa_enrollment_bypasses")
			if _, err := issue(tc.at); err == nil {
				t.Fatal("新しい許可を保存できないのに再発行が成功した")
			}
			assertActive(first)
			if len(*events) != 0 {
				t.Fatalf("events=%v, want none", eventTypes(*events))
			}

			restore()
			second, err := issue(tc.at)
			if err != nil {
				t.Fatalf("やり直した再発行: %v", err)
			}
			assertActive(second)
			if got := eventTypes(*events); !slices.Equal(got, []string{tc.ended, "MfaEnrollmentBypassIssued"}) {
				t.Fatalf("events=%v", got)
			}
		})
	}
}
