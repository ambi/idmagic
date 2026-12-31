package handlers_http_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"
	trusteddeviceusecases "github.com/ambi/idmagic/idmagic/authentication/internal/trusteddevice/usecases"
	trusteddevicedomain "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/entropy"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// credentialState は、資格情報を変える操作が一緒に確定しなければならない状態である。
type credentialState struct {
	passwordHash string
	mfaEnrolled  bool
	totp         bool
	webAuthn     int
	devices      int
}

func (f *authRefusalFixture) credentialState(t *testing.T) credentialState {
	t.Helper()
	ctx := testing_tenant.Default(context.Background())
	user, err := f.users.FindBySub(ctx, authRefusalAlice)
	if err != nil || user == nil {
		t.Fatalf("user=%+v err=%v", user, err)
	}
	factor, err := f.factors.Find(ctx, authRefusalAlice, spec.MfaFactorTOTP)
	if err != nil {
		t.Fatal(err)
	}
	credentials, err := f.credentials.ListBySub(ctx, authRefusalAlice)
	if err != nil {
		t.Fatal(err)
	}
	return credentialState{
		passwordHash: user.PasswordHash, mfaEnrolled: user.MfaEnrolled,
		totp: factor != nil, webAuthn: len(credentials), devices: f.activeTrustedDevices(t, authRefusalAlice),
	}
}

// 資格情報の変更だけが確定すると、やり直しは現在のパスワードの不一致や登録済みとして拒否され、
// 変更の前の端末が期限まで第二要素を省き続ける。
//
//spec:covers REQ-AUTHENTICATION-028, EX-AUTHENTICATION-028-08, REQ-AUTHENTICATION-010, REQ-AUTHENTICATION-011, REQ-AUTHENTICATION-012, REQ-AUTHENTICATION-016, REQ-AUTHENTICATION-022, REQ-AUTHENTICATION-038: 端末の失効か mfa_enrolled を保存できなければ資格情報も変わらず、同じ要求のやり直しで最後まで終わり、以前の端末の cookie で第二要素を省けないこと。
func TestCredentialChangesAreCommittedWithTheirDeviceRevocation(t *testing.T) {
	for _, entry := range deviceRevokingEntries() {
		if entry.keepsCredentials {
			continue
		}
		for _, refused := range []string{"trusted_devices", "users"} {
			t.Run(entry.name+"/"+refused+" を保存できない", func(t *testing.T) {
				fixture := newAuthRefusalServer(t)
				ctx := testing_tenant.Default(context.Background())
				request := entry.arrange(t, fixture)
				before := fixture.credentialState(t)
				// 要素に合わせておき、要素を変える操作が mfa_enrolled の書き込みを必ず起こすようにする。
				if _, err := pgstore.DB(t).Exec(ctx, "UPDATE users SET mfa_enrolled = $2 WHERE id = $1", authRefusalAlice, before.totp || before.webAuthn > 0); err != nil {
					t.Fatal(err)
				}
				now := time.Now().UTC()
				device, cookie, err := trusteddevicedomain.NewTrustedDevice(
					tenancydomain.DefaultTenantID, authRefusalAlice, "Firefox on macOS", time.Hour, now, entropy.Crypto(),
				)
				if err != nil {
					t.Fatal(err)
				}
				if err := fixture.devices.Create(ctx, device); err != nil {
					t.Fatal(err)
				}
				before = fixture.credentialState(t)

				restore := testing_rows.RefuseWrites(t, pgstore.DB(t), "UPDATE", refused)
				if failed := fixture.send(t, request); failed.Code != http.StatusInternalServerError {
					t.Fatalf("status=%d body=%s, want 500", failed.Code, failed.Body.String())
				}
				if after := fixture.credentialState(t); after != before {
					t.Fatalf("失敗した操作の後の状態 = %+v、%+v のままのはず", after, before)
				}

				restore()
				if retried := fixture.send(t, request); retried.Code >= http.StatusBadRequest {
					t.Fatalf("やり直し status=%d body=%s", retried.Code, retried.Body.String())
				}
				after := fixture.credentialState(t)
				if after.devices != 0 || after.mfaEnrolled != (after.totp || after.webAuthn > 0) {
					t.Fatalf("やり直しの後の状態 = %+v、端末がなく mfa_enrolled が要素と一致するはず", after)
				}
				if after.passwordHash == before.passwordHash && after.totp == before.totp && after.webAuthn == before.webAuthn {
					t.Fatalf("やり直しで資格情報が変わっていない: %+v", after)
				}
				result, err := trusteddeviceusecases.Evaluate(ctx, trusteddeviceusecases.Deps{Repo: fixture.devices},
					tenancydomain.DefaultTenantID, authRefusalAlice, cookie, time.Hour, now)
				if err != nil || result.Trusted {
					t.Fatalf("以前の端末の照合 = (%+v, %v)、信頼しないはず", result, err)
				}
			})
		}
	}
}
