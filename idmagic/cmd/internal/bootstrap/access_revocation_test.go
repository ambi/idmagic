package bootstrap

import (
	"context"
	"testing"
	"time"

	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// 本番の組み立てが、User を止める変更とパスワードの変更に、失効エポックの記録を結んでいることを確かめる。
// 結び忘れても変更は成功するので、反応器を通さずに保存先だけを動かして見分ける。
//
//spec:covers REQ-SHAREDSIGNALS-012: 本番の組み立てで、User の無効化とパスワードの変更が、変更と一緒に失効エポックを進めること。
func TestProductionAssemblyRecordsTheEpochWithTheChange(t *testing.T) {
	ctx := context.Background()
	deps, err := assembleForTest(t)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Microsecond)
	tenantID := rows.ID("access-revocation")
	if err := testing_tenant.Put(ctx, deps.Tenancy.TenantRepo, &tenancydomain.Tenant{ID: tenantID, Realm: tenantID, Status: tenancydomain.TenantStatusActive, DisplayName: "T", CreatedAt: now, UpdatedAt: now}); err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		reason ssdomain.RevocationReason
		change func(userID string) error
	}{
		"無効化": {ssdomain.RevocationReasonUserDisabled, func(userID string) error {
			_, err := deps.IdManagement.UserRepo.Update(ctx, userID, func(user *userdomain.User) (bool, error) {
				user.Lifecycle.Status, user.Lifecycle.StatusChangedAt, user.UpdatedAt = idmdomain.UserStatusDisabled, &now, now
				return true, nil
			})
			return err
		}},
		"パスワードの変更": {ssdomain.RevocationReasonPasswordChanged, func(userID string) error {
			_, err := deps.Authentication.PasswordChanges.ApplyChange(ctx, passwordports.PasswordChange{
				UserID: userID, Now: now, PasswordEncoded: "new-hash",
				Apply: func(user *userdomain.User) (bool, error) {
					user.PasswordHash, user.UpdatedAt = "new-hash", now
					return true, nil
				},
			})
			return err
		}},
	} {
		t.Run(name, func(t *testing.T) {
			userID := rows.ID("access-revocation-" + string(tc.reason))
			if err := testing_put.User(ctx, deps.IdManagement.UserRepo, &userdomain.User{
				ID: userID, TenantID: tenantID, PreferredUsername: string(tc.reason), PasswordHash: "hash",
				Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive}, CreatedAt: now, UpdatedAt: now,
			}); err != nil {
				t.Fatal(err)
			}
			if err := tc.change(userID); err != nil {
				t.Fatal(err)
			}
			epoch, err := deps.SharedSignals.UserRevocationEpochRepo.FindByUser(ctx, tenantID, userID)
			if err != nil || epoch == nil || epoch.Reason != tc.reason || !epoch.Epoch.Equal(now) {
				t.Fatalf("epoch=%+v err=%v, want reason=%s at %v", epoch, err, tc.reason, now)
			}
		})
	}
}
