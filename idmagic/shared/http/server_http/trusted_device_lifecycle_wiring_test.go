package server_http_test

// IdManagement の管理 API が利用者を止めたとき、Authentication の記憶済みの端末が失効する結線を
// 確かめる。Authentication の経路が受ける契機は、Authentication の
// TestCredentialChangingEntryPointsRevokeEveryTrustedDevice が確かめる。

import (
	"context"
	"net/http"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/authentication"
	trusteddevicedomain "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/domain"
	trusteddeviceports "github.com/ambi/idmagic/idmagic/authentication/trusteddevice/ports"
	httpadapter "github.com/ambi/idmagic/idmagic/shared/http/server_http"
	"github.com/ambi/idmagic/idmagic/shared/security/entropy"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

func seedTrustedDevice(t *testing.T, devices trusteddeviceports.TrustedDeviceRepository, userID string) string {
	t.Helper()
	device, _, err := trusteddevicedomain.NewTrustedDevice(
		tenancydomain.DefaultTenantID, userID, "Firefox on macOS", 30*24*time.Hour, time.Now().UTC(), entropy.Crypto(),
	)
	if err != nil {
		t.Fatal(err)
	}
	if err := devices.Create(testing_tenant.Default(context.Background()), device); err != nil {
		t.Fatal(err)
	}
	return device.ID
}

func activeTrustedDevices(t *testing.T, devices trusteddeviceports.TrustedDeviceRepository, userID string) int {
	t.Helper()
	active, err := devices.ListActiveByUser(
		testing_tenant.Default(context.Background()), tenancydomain.DefaultTenantID, userID, time.Now().UTC(),
	)
	if err != nil {
		t.Fatal(err)
	}
	return len(active)
}

// 管理者が利用者を無効化しても削除を予約しても、その利用者の記憶済みの端末はすべて失効し、
// 端末ごとに TrustedDeviceRevoked が一度だけ残る。ほかの利用者の端末は残る。
//
//spec:covers REQ-AUTHENTICATION-028, EX-AUTHENTICATION-028-05: 管理者による無効化と削除の予約のいずれでも、記憶済みの端末がすべて失効することを固定する。
func TestUserLifecycleRevokesEveryTrustedDevice(t *testing.T) {
	for _, entry := range []struct {
		name, method, path string
	}{
		{"管理者が無効化する", http.MethodPost, "/api/admin/v1/users/" + rows.ID("regular") + "/disable"},
		{"管理者が削除を予約する", http.MethodDelete, "/api/admin/v1/users/" + rows.ID("regular")},
	} {
		t.Run(entry.name, func(t *testing.T) {
			devices := pgAuthn(t).TrustedDeviceRepo
			var events []spec.DomainEvent
			server := newIdmWiringServer(t, httpadapter.Deps{
				Authentication: authentication.Module{TrustedDeviceRepo: devices},
				Emit:           func(event spec.DomainEvent) { events = append(events, event) },
			})
			deviceIDs := map[string]bool{
				seedTrustedDevice(t, devices, rows.ID("regular")): false,
				seedTrustedDevice(t, devices, rows.ID("regular")): false,
			}
			// 対照の主体。他人の端末まで巻き添えにする実装を見分ける。
			seedTrustedDevice(t, devices, rows.ID("admin"))

			var body any
			if entry.method == http.MethodPost {
				body = map[string]any{}
			}
			if response := server.admin(t, entry.method, entry.path, body); response.Code >= http.StatusBadRequest {
				t.Fatalf("status=%d body=%s", response.Code, response.Body.String())
			}
			if got := activeTrustedDevices(t, devices, rows.ID("regular")); got != 0 {
				t.Fatalf("記憶済みの端末が %d 台残っている", got)
			}
			if got := activeTrustedDevices(t, devices, rows.ID("admin")); got != 1 {
				t.Fatalf("他人の端末まで失効した: 残り %d 台", got)
			}
			for _, event := range events {
				revoked, ok := event.(*trusteddevicedomain.TrustedDeviceRevoked)
				if !ok {
					continue
				}
				seen, exists := deviceIDs[revoked.DeviceID]
				if !exists || seen || revoked.UserID != rows.ID("regular") || revoked.TenantID != tenancydomain.DefaultTenantID {
					t.Fatalf("失効イベントの対象が誤っているか重複している: %+v", revoked)
				}
				deviceIDs[revoked.DeviceID] = true
			}
			for id, emitted := range deviceIDs {
				if !emitted {
					t.Errorf("端末 %s の TrustedDeviceRevoked が発行されていない", id)
				}
			}
		})
	}
}
