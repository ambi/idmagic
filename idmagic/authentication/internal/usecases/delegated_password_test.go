package usecases_test

import (
	"context"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"

	pgstore "github.com/ambi/idmagic/idmagic/authentication/internal/testing_pgstore"

	sessionpg "github.com/ambi/idmagic/idmagic/authentication/internal/session/db_postgres"
	passwordports "github.com/ambi/idmagic/idmagic/authentication/password/ports"
	sessionports "github.com/ambi/idmagic/idmagic/authentication/session/ports"
	signinports "github.com/ambi/idmagic/idmagic/authentication/signin/ports"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type delegatedPassword struct {
	result passwordports.PasswordVerification
	calls  int
}

type identifierDelegate struct{ delegatedPassword }

func (d *identifierDelegate) VerifyIdentifierPassword(_ context.Context, _ string, _ passwordports.DirectoryIdentifier, _, _ string) (passwordports.PasswordVerification, error) {
	d.calls++
	return d.result, nil
}

//spec:covers REQ-WSFEDERATION-004, REQ-AUTHENTICATION-007: 代替サインイン名と通常のユーザー名の試行制限を共有し、正しいパスワードでも制限中は拒否する。
func TestAlternateIdentifierSharesAccountThrottle(t *testing.T) {
	p, ctx := passwordFixture(t, "local-password-9182", 0, nil)
	user, err := p.UserRepo.FindByUsername(ctx, tenantports.TenantID(ctx), "alice")
	if err != nil || user == nil {
		t.Fatalf("user: %v %v", user, err)
	}
	module := idmanagement.NewPostgresModule(pgstore.DB(t))
	const key = "ad_upn"
	if err := testing_put.UserAttributeSchema(ctx, module.AttrSchemaRepo, &userdomain.TenantUserAttributeSchema{TenantID: user.TenantID, Attributes: []userdomain.UserAttributeDef{{Key: key, Type: idmdomain.AttributeTypeString, Unique: true, CaseInsensitive: true, Visibility: idmdomain.AttrVisibilityAdminReadable}}, CreatedAt: time.Now(), UpdatedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	user.Attributes = map[string]userdomain.AttributeValue{key: {Type: idmdomain.AttributeTypeString, String: new("alice@corp.local")}}
	if err := testing_put.User(ctx, module.UserRepo, user); err != nil {
		t.Fatal(err)
	}
	p.UserRepo = module.UserRepo
	p.LoginAttemptThrottle = &sessionpg.LoginAttemptThrottle{Pool: pgstore.DB(t), Configs: sessionports.LoginThrottleConfigs{Account: sessionports.LoginThrottleConfig{MaxFailures: 2, WindowSeconds: 60, LockoutSeconds: 60}}}
	delegate := &identifierDelegate{delegatedPassword{result: passwordports.PasswordVerification{Delegated: true}}}
	p.PasswordDelegation = delegate
	identifier := &passwordports.DirectoryIdentifier{AttributeKey: key, ConnectorID: "connector"}
	for _, attempt := range []signinports.PasswordAttempt{
		{Username: "ALICE@CORP.LOCAL", Password: "wrong", Identifier: identifier},
		{Username: "alice", Password: "wrong"},
	} {
		got, err := p.AuthenticatePassword(ctx, attempt)
		if err != nil || got.Refusal != signinports.PasswordRefusalInvalidCredentials {
			t.Fatalf("failure: %+v %v", got, err)
		}
	}
	delegate.result.Accepted = true
	got, err := p.AuthenticatePassword(ctx, signinports.PasswordAttempt{Username: "alice@corp.local", Password: "correct", Identifier: identifier})
	if err != nil || got.Refusal != signinports.PasswordRefusalThrottled || delegate.calls != 2 {
		t.Fatalf("throttle: %+v %v calls=%d", got, err, delegate.calls)
	}
}

func (d *delegatedPassword) VerifyPassword(context.Context, string, string) (passwordports.PasswordVerification, error) {
	d.calls++
	return d.result, nil
}

func (*delegatedPassword) WithLocalPasswordWrite(context.Context, string, func() error) error {
	return passwordports.ErrPasswordDelegated
}

//spec:covers REQ-AUTHENTICATION-044: 委譲対象はローカルハッシュの有無とポリシーに依存せず、AD の拒否をローカルで成功へ変えない。
func TestDelegatedPasswordNeverFallsBackToLocalCredentials(t *testing.T) {
	p, ctx := passwordFixture(t, "local-password-9182", 0, func(u *userdomain.User) { u.PasswordHash = "" })
	delegate := &delegatedPassword{result: passwordports.PasswordVerification{Delegated: true, Accepted: true}}
	p.PasswordDelegation = delegate
	got, err := p.AuthenticatePassword(ctx, signinports.PasswordAttempt{Username: "alice", Password: "ad"})
	if err != nil || got.User == nil || got.Refusal != "" || delegate.calls != 1 {
		t.Fatalf("delegated password: outcome=%+v err=%v calls=%d", got, err, delegate.calls)
	}
	p, ctx = passwordFixture(t, "local-password-9182", 0, nil)
	delegate.result.Accepted = false
	p.PasswordDelegation = delegate
	got, err = p.AuthenticatePassword(ctx, signinports.PasswordAttempt{Username: "alice", Password: "local-password-9182"})
	if err != nil || got.User != nil || got.Refusal != signinports.PasswordRefusalInvalidCredentials {
		t.Fatalf("local fallback: outcome=%+v err=%v", got, err)
	}
}
