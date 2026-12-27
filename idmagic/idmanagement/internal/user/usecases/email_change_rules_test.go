package usecases_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/notification/email_memory"
	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	"github.com/ambi/idmagic/idmagic/shared/notification/template"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

type failingEmailSender struct {
	attempted []notificationports.EmailMessage
}

func (s *failingEmailSender) SendEmail(_ context.Context, message notificationports.EmailMessage) bool {
	s.attempted = append(s.attempted, message)
	return false
}

func emailChangeRulesUser(users *pgstore.UserRepository, verified bool, actions ...idmdomain.RequiredAction) {
	now := time.Date(2026, 6, 21, 12, 0, 0, 0, time.UTC)
	current := "alice@example.test"
	users.Seed(&userdomain.User{
		ID: pgstore.ID("user-alice"), PreferredUsername: "alice", PasswordHash: "unused",
		Email: &current, EmailVerified: verified, CreatedAt: now, UpdatedAt: now,
		Lifecycle: userdomain.UserLifecycle{Status: idmdomain.UserStatusActive, RequiredActions: actions},
	})
}

//spec:covers EX-IDMANAGEMENT-053-01: 表示名付きの新しいアドレスからアドレスだけを取り出して小文字にし、確認のリンクを発行者の /account/email/verify に置くこと。
func TestRequestEmailChangeExtractsAndLowercasesTheAddress(t *testing.T) {
	users := pgstore.NewUserRepository(t)
	emailChangeRulesUser(users, true)
	sender := &email_memory.NoopEmailSender{}
	if err := userusecases.RequestEmailChange(testing_tenant.Default(context.Background()), userusecases.RequestEmailChangeDeps{
		UserRepo: users, TokenStore: pgstore.NewEmailChangeTokenStore(t), Notifier: newTestNotifier(sender), Issuer: "http://idp.test/",
	}, userusecases.RequestEmailChangeInput{Sub: pgstore.ID("user-alice"), NewEmail: "Alice <Alice.New@Example.TEST>", Now: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if len(sender.Sent) != 1 || sender.Sent[0].To != "alice.new@example.test" {
		t.Fatalf("sent=%+v, want one message to alice.new@example.test", sender.Sent)
	}
	if !strings.Contains(sender.Sent[0].Text, "http://idp.test/account/email/verify?token=") {
		t.Fatalf("確認のリンクが本文に無い: %q", sender.Sent[0].Text)
	}
}

//spec:covers EX-IDMANAGEMENT-053-02: 確認済みの現在のアドレスと大文字と小文字だけが異なるアドレスを email_unchanged で拒否し、未確認なら受け付けること。
func TestRequestEmailChangeRejectsTheVerifiedCurrentAddressOnly(t *testing.T) {
	for _, verified := range []bool{true, false} {
		users := pgstore.NewUserRepository(t)
		emailChangeRulesUser(users, verified)
		err := userusecases.RequestEmailChange(testing_tenant.Default(context.Background()), userusecases.RequestEmailChangeDeps{
			UserRepo: users, TokenStore: pgstore.NewEmailChangeTokenStore(t),
			Notifier: newTestNotifier(&email_memory.NoopEmailSender{}), Issuer: "http://idp.test",
		}, userusecases.RequestEmailChangeInput{Sub: pgstore.ID("user-alice"), NewEmail: "ALICE@example.test", Now: time.Now().UTC()})
		if verified && !errors.Is(err, userusecases.ErrEmailUnchanged) {
			t.Fatalf("確認済み: err=%v, want ErrEmailUnchanged", err)
		}
		if !verified && err != nil {
			t.Fatalf("未確認: err=%v, want accepted", err)
		}
	}
}

//spec:covers REQ-IDMANAGEMENT-053: 確認メールの送信の失敗を返した後も、発行した確認リンクを有効期限まで利用できること。
func TestRequestEmailChangeKeepsTheTokenWhenDeliveryFails(t *testing.T) {
	users := pgstore.NewUserRepository(t)
	emailChangeRulesUser(users, true)
	sender := &failingEmailSender{}
	store := pgstore.NewEmailChangeTokenStore(t)
	ctx := testing_tenant.Default(context.Background())
	now := time.Now().UTC()
	err := userusecases.RequestEmailChange(ctx, userusecases.RequestEmailChangeDeps{
		UserRepo: users, TokenStore: store,
		Notifier: &template.Notifier{Sender: sender, SystemDefaultLocale: "en"}, Issuer: "http://idp.test",
	}, userusecases.RequestEmailChangeInput{Sub: pgstore.ID("user-alice"), NewEmail: "new@example.test", Now: now})
	if err == nil {
		t.Fatal("送信に失敗した起票が成功した")
	}
	if len(sender.attempted) != 1 {
		t.Fatalf("attempts=%d, want 1", len(sender.attempted))
	}
	confirmed, err := userusecases.ConfirmEmailChange(ctx, userusecases.ConfirmEmailChangeDeps{UserRepo: users, TokenStore: store},
		userusecases.ConfirmEmailChangeInput{Token: tokenFromMessage(t, sender.attempted[0].Text), Now: now.Add(29 * time.Minute)})
	if err != nil || confirmed.Email == nil || *confirmed.Email != "new@example.test" {
		t.Fatalf("確認結果=%v err=%v, want new@example.test", confirmed, err)
	}
}

//spec:covers EX-IDMANAGEMENT-054-01: 確定が email_verified を true にし、必須操作 verify_email を外し、EmailChanged と UserRequiredActionCleared を発行して UserUpdated を発行しないこと。
func TestConfirmEmailChangeVerifiesTheAddressAndClearsVerifyEmail(t *testing.T) {
	users := pgstore.NewUserRepository(t)
	emailChangeRulesUser(users, false, idmdomain.RequiredActionVerifyEmail, idmdomain.RequiredActionUpdatePassword)
	store := pgstore.NewEmailChangeTokenStore(t)
	sender := &email_memory.NoopEmailSender{}
	now := time.Now().UTC()
	if err := userusecases.RequestEmailChange(testing_tenant.Default(context.Background()), userusecases.RequestEmailChangeDeps{
		UserRepo: users, TokenStore: store, Notifier: newTestNotifier(sender), Issuer: "http://idp.test",
	}, userusecases.RequestEmailChangeInput{Sub: pgstore.ID("user-alice"), NewEmail: "new@example.test", Now: now}); err != nil {
		t.Fatal(err)
	}
	var events []string
	if _, err := userusecases.ConfirmEmailChange(testing_tenant.Default(context.Background()), userusecases.ConfirmEmailChangeDeps{
		UserRepo: users, TokenStore: store, Emit: func(event spec.DomainEvent) { events = append(events, event.EventType()) },
	}, userusecases.ConfirmEmailChangeInput{Token: tokenFromMessage(t, sender.Sent[0].Text), Now: now.Add(time.Minute)}); err != nil {
		t.Fatal(err)
	}
	stored, _ := users.FindBySub(testing_tenant.Default(context.Background()), pgstore.ID("user-alice"))
	if !stored.EmailVerified || len(stored.Lifecycle.RequiredActions) != 1 || stored.Lifecycle.RequiredActions[0] != idmdomain.RequiredActionUpdatePassword {
		t.Fatalf("verified=%v actions=%v, want verified and only update_password", stored.EmailVerified, stored.Lifecycle.RequiredActions)
	}
	if strings.Join(events, ",") != "EmailChanged,UserRequiredActionCleared" {
		t.Fatalf("events=%v, want [EmailChanged UserRequiredActionCleared]", events)
	}
}
