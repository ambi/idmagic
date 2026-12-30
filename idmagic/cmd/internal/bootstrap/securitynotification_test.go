package bootstrap

// 主要ユースケース追跡: REQ-AUTHENTICATION-030。

// 配信点 (NewEmitFunc) からセキュリティ通知が実際に出ること。ここが繋がって
// いなければ、ディスパッチャーの単体テストが通っていても本番では 1 通も届かない。
// Run を同期実行に差し替えるので、送信の完了を待つための待ち合わせは要らない。

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"

	"github.com/ambi/idmagic/idmagic/audit"
	"github.com/ambi/idmagic/idmagic/authentication"
	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/oauth2"
	sinks_console "github.com/ambi/idmagic/idmagic/shared/events/sinks_console"
	"github.com/ambi/idmagic/idmagic/shared/logging"
	"github.com/ambi/idmagic/idmagic/tenancy"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

func newSecurityNotificationDeps(t *testing.T) (*Dependencies, *captureEmailSender) {
	t.Helper()
	ctx := context.Background()
	now := time.Now().UTC()

	db := rows.Isolated(t)
	module := tenancy.NewPostgresModule(db)
	tenants := module.TenantRepo
	if err := testing_tenant.Put(ctx, tenants, &tenancydomain.Tenant{
		ID: rows.ID("tenant-a"), Realm: "acme", DisplayName: "Acme Inc.",
		Status: tenancydomain.TenantStatusActive, CreatedAt: now, UpdatedAt: now,
	}); err != nil {
		t.Fatal(err)
	}
	users := idmanagement.NewPostgresModule(db).UserRepo
	email := "alice@example.test"
	err := testing_put.User(context.Background(), users, &userdomain.User{
		ID: rows.ID("user-1"), TenantID: rows.ID("tenant-a"), PreferredUsername: "alice",
		Email: &email, EmailVerified: true,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive},
		CreatedAt: now, UpdatedAt: now,
	})
	if err != nil {
		t.Fatal(err)
	}

	sender := &captureEmailSender{}
	deps := &Dependencies{
		Tenancy: tenancy.Module{
			TenantRepo:            tenants,
			BrandingRepo:          module.BrandingRepo,
			NotificationTemplates: module.NotificationTemplates,
		},
		IdManagement: idmanagement.Module{UserRepo: users},
		Authentication: authentication.Module{
			NotificationPreferenceRepo: authentication.NewPostgresModule(db, nil, idmanagement.UserWriterInTx).NotificationPreferenceRepo,
			KnownSignInDeviceRepo:      authentication.NewPostgresModule(db, nil, idmanagement.UserWriterInTx).KnownSignInDeviceRepo,
		},
		Audit:  audit.Module{},
		OAuth2: oauth2.Module{EventSink: sinks_console.NewConsoleSink()},
	}
	deps.Notification.EmailSender = sender
	// 送信を同期で走らせる。既定は goroutine で、認証中のリクエストを待たせない。
	deps.SecurityNotifications.Run = func(task func()) { task() }
	deps.SecurityNotifications.IssuerResolver = func(context.Context, string) string {
		return "https://idp.example.test/realms/acme"
	}
	if err := AssembleNotification(deps, loadSharedConfigOrFatal(t, map[string]string{})); err != nil {
		t.Fatal(err)
	}
	return deps, sender
}

func TestEmitFuncSendsSecurityNotificationsForCatalogEvents(t *testing.T) {
	deps, sender := newSecurityNotificationDeps(t)
	emit := deps.NewEmitFunc(logging.Default())

	emit(&authdomain.PasswordChanged{At: time.Now().UTC(), TenantID: rows.ID("tenant-a"), UserID: rows.ID("user-1")})
	if len(sender.sent) != 1 {
		t.Fatalf("sent=%d, want 1 security notification", len(sender.sent))
	}
	message := sender.sent[0]
	if message.To != "alice@example.test" {
		t.Errorf("To=%q, want the stored verified address", message.To)
	}
	if !strings.Contains(message.Text, "https://idp.example.test/realms/acme/account/security") {
		t.Errorf("the body carries no security review link:\n%s", message.Text)
	}
}

// カタログに無いイベントは通知を生まない。配信点は全イベントを通るので、ここが
// 効いていないと監査に載る事象すべてがメールになる。
func TestEmitFuncIgnoresEventsOutsideTheCatalog(t *testing.T) {
	deps, sender := newSecurityNotificationDeps(t)
	emit := deps.NewEmitFunc(logging.Default())

	emit(&authdomain.AuthenticationFailed{
		At: time.Now().UTC(), TenantID: rows.ID("tenant-a"), Username: "alice", Reason: "invalid_credentials",
	})
	emit(&authdomain.StepUpCompleted{
		At: time.Now().UTC(), TenantID: rows.ID("tenant-a"), UserID: rows.ID("user-1"), SessionID: "s1", Method: "password",
	})
	if len(sender.sent) != 0 {
		t.Fatalf("sent=%d, want none for events outside the catalog", len(sender.sent))
	}
}

// ディスパッチャーが発行するイベントも同じ配信点を通るが、その種別はカタログに無いので
// 通知は連鎖しない。
func TestEmitFuncDoesNotChainNotifications(t *testing.T) {
	deps, sender := newSecurityNotificationDeps(t)
	emit := deps.NewEmitFunc(logging.Default())

	emit(&authdomain.PasswordChanged{At: time.Now().UTC(), TenantID: rows.ID("tenant-a"), UserID: rows.ID("user-1")})
	if len(sender.sent) != 1 {
		t.Fatalf("sent=%d, want exactly one message rather than a chain", len(sender.sent))
	}
}
