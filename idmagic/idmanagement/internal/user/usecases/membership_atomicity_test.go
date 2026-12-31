package usecases_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	idmdomain "github.com/ambi/idmagic/idmagic/idmanagement/domain"
	groupdomain "github.com/ambi/idmagic/idmagic/idmanagement/group/domain"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	"github.com/ambi/idmagic/idmagic/idmanagement/testing_put"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/notification/email_memory"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// refuseWrites は、table への operation を DB の側で失敗させ、元に戻す関数を返す。
func refuseWrites(t *testing.T, operation, table string) (restore func()) {
	t.Helper()
	exec := func(statement string) {
		t.Helper()
		if _, err := pgstore.DB(t).Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	name := "refuse_" + table
	drop := "DROP TRIGGER IF EXISTS " + name + " ON " + table
	exec("CREATE OR REPLACE FUNCTION " + name + "() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'injected failure'; END $$")
	exec("CREATE TRIGGER " + name + " BEFORE " + operation + " ON " + table + " FOR EACH ROW EXECUTE FUNCTION " + name + "()")
	t.Cleanup(func() { exec(drop) })
	return func() { exec(drop) }
}

func inDepartment(name string) func(*userdomain.User) {
	return func(user *userdomain.User) { user.Attributes = department(name) }
}

func department(name string) map[string]userdomain.AttributeValue {
	return map[string]userdomain.AttributeValue{"department": {Type: idmdomain.AttributeTypeString, String: &name}}
}

// membershipChange は、有効な規則の評価を変える User の操作である。
type membershipChange struct {
	name string
	// rule が空なら、department が Engineering の User を所属させる。
	rule string
	// seed は操作の前の User を決める。nil なら操作が alice を作る。
	seed   func(*userdomain.User)
	member bool
	// prepare は、所属の書き込みを失敗させる前に済ませ、操作を返す。
	prepare func(t *testing.T, ctx context.Context, f *userRulesFixture) func() error
}

func adminChange(run func(ctx context.Context, f *userRulesFixture) error) func(*testing.T, context.Context, *userRulesFixture) func() error {
	return func(_ *testing.T, ctx context.Context, f *userRulesFixture) func() error {
		return func() error { return run(ctx, f) }
	}
}

func membershipChanges() []membershipChange {
	alice := pgstore.ID("alice")
	return []membershipChange{
		{name: "管理者が属性を変えて外れる", seed: inDepartment("Engineering"), member: true, prepare: adminChange(func(ctx context.Context, f *userRulesFixture) error {
			attributes := department("Sales")
			_, err := userusecases.UpdateUser(ctx, f.deps, userusecases.UpdateUserInput{ActorUserID: "admin", Sub: alice, Attributes: &attributes, Now: userRulesNow})
			return err
		})},
		{name: "管理者が属性を変えて加わる", seed: inDepartment("Sales"), prepare: adminChange(func(ctx context.Context, f *userRulesFixture) error {
			attributes := department("Engineering")
			_, err := userusecases.UpdateUser(ctx, f.deps, userusecases.UpdateUserInput{ActorUserID: "admin", Sub: alice, Attributes: &attributes, Now: userRulesNow})
			return err
		})},
		{name: "有効化", seed: func(user *userdomain.User) {
			inDepartment("Engineering")(user)
			user.Lifecycle.Status = idmdomain.UserStatusDisabled
		}, prepare: adminChange(func(ctx context.Context, f *userRulesFixture) error {
			_, err := userusecases.SetUserDisabled(ctx, f.deps, "admin", alice, false, userRulesNow)
			return err
		})},
		{name: "無効化", seed: inDepartment("Engineering"), member: true, prepare: adminChange(func(ctx context.Context, f *userRulesFixture) error {
			_, err := userusecases.SetUserDisabled(ctx, f.deps, "admin", alice, true, userRulesNow)
			return err
		})},
		{name: "復元", seed: func(user *userdomain.User) {
			inDepartment("Engineering")(user)
			pendingSince(userRulesNow.Add(-time.Hour))(user)
		}, prepare: adminChange(func(ctx context.Context, f *userRulesFixture) error {
			_, err := userusecases.RestoreUser(ctx, f.deps, "admin", alice, userRulesNow)
			return err
		})},
		{name: "JIT の作成", prepare: adminChange(func(ctx context.Context, f *userRulesFixture) error {
			_, err := userusecases.ProvisionFederatedUser(ctx, f.deps, userusecases.ProvisionFederatedUserInput{PreferredUsername: "alice", Attributes: department("Engineering"), Now: userRulesNow})
			return err
		})},
		{name: "管理者の作成", rule: `user.preferred_username == "alice"`, prepare: adminChange(func(ctx context.Context, f *userRulesFixture) error {
			_, err := userusecases.CreateUser(ctx, f.deps, userusecases.CreateUserInput{ActorUserID: "admin", PreferredUsername: "alice", Password: "initial-password-9182", Now: userRulesNow})
			return err
		})},
		{name: "本人のプロフィールの編集", rule: `user.given_name == "Alice"`, seed: func(*userdomain.User) {}, prepare: adminChange(func(ctx context.Context, f *userRulesFixture) error {
			given := "Alice"
			_, _, err := userusecases.UpdateUserProfile(ctx, userusecases.AccountProfileDeps{UserRepo: f.users, AttrSchemaRepo: f.deps.AttrSchemaRepo, Emit: f.deps.Emit}, userusecases.UpdateUserProfileInput{Sub: alice, GivenName: &given, Now: userRulesNow})
			return err
		})},
		{name: "メールアドレスの変更の確定", rule: `user.email.endsWith("@eng.test")`, seed: func(*userdomain.User) {}, prepare: func(t *testing.T, ctx context.Context, f *userRulesFixture) func() error {
			t.Helper()
			tokens := pgstore.NewEmailChangeTokenStore(t) //nolint:contextcheck,nolintlint // 準備の補助はテストの文脈から自分の文脈を作る。
			sender := &email_memory.NoopEmailSender{}
			if err := userusecases.RequestEmailChange(ctx, userusecases.RequestEmailChangeDeps{
				UserRepo: f.users, TokenStore: tokens, Notifier: newTestNotifier(sender), Issuer: "http://idp.test",
			}, userusecases.RequestEmailChangeInput{Sub: alice, NewEmail: "alice@eng.test", Now: userRulesNow}); err != nil {
				t.Fatal(err)
			}
			token := tokenFromMessage(t, sender.Sent[0].Text)
			return func() error {
				_, err := userusecases.ConfirmEmailChange(ctx, userusecases.ConfirmEmailChangeDeps{UserRepo: f.users, TokenStore: tokens}, userusecases.ConfirmEmailChangeInput{Token: token, Now: userRulesNow})
				return err
			}
		}},
	}
}

//spec:covers EX-IDMANAGEMENT-122-01, REQ-IDMANAGEMENT-122: 所属を書けなければ User も変えず、やり直しで両方を確定すること。
func TestUserChangeAndDynamicMembershipAreCommittedTogether(t *testing.T) {
	for _, tc := range membershipChanges() {
		t.Run(tc.name, func(t *testing.T) {
			f := newUserRulesFixture(t)
			ctx := testing_tenant.Default(context.Background())
			groups, schemas := dynamicDepartmentGroup(t)
			f.deps.AttrSchemaRepo = schemas
			if tc.rule != "" {
				if err := testing_put.DynamicRule(ctx, groups, &groupdomain.DynamicGroupRule{
					GroupID: pgstore.ID("dyn-eng"), TenantID: tenancydomain.DefaultTenantID, Expression: tc.rule,
					Enabled: true, Version: 1, ReferencedAttributes: []string{"email"}, CreatedAt: userRulesNow, UpdatedAt: userRulesNow,
				}); err != nil {
					t.Fatal(err)
				}
			}
			if tc.seed != nil {
				f.seed("alice", tc.seed)
			}
			isMember := func() bool {
				t.Helper()
				members, err := groups.ListMembersByGroup(ctx, tenancydomain.DefaultTenantID, pgstore.ID("dyn-eng"))
				if err != nil {
					t.Fatal(err)
				}
				return len(members) == 1
			}
			if tc.member {
				version := int64(1)
				if _, err := groups.AddMember(ctx, &groupdomain.GroupMember{
					GroupID: pgstore.ID("dyn-eng"), UserID: pgstore.ID("alice"), Source: groupdomain.MembershipSourceDynamicRule, RuleVersion: &version, CreatedAt: userRulesNow,
				}); err != nil {
					t.Fatal(err)
				}
			}
			if isMember() != tc.member {
				t.Fatalf("前提が壊れている: 所属=%v", !tc.member)
			}
			find := func() *userdomain.User {
				t.Helper()
				user, err := f.users.FindByUsername(ctx, tenancydomain.DefaultTenantID, "alice")
				if err != nil {
					t.Fatal(err)
				}
				return user
			}
			run := tc.prepare(t, ctx, f)
			before := find()

			restore := refuseWrites(t, "INSERT OR DELETE", "group_members")
			if err := run(); err == nil {
				t.Fatal("所属を書けない操作が成功した")
			}
			if after := find(); !reflect.DeepEqual(after, before) {
				t.Fatalf("失敗した操作が User を変えた: %+v, want %+v", after, before)
			}
			if isMember() != tc.member {
				t.Fatal("失敗した操作が所属を変えた")
			}
			usage, err := f.quota.GetUsage(ctx, tenancydomain.DefaultTenantID)
			if err != nil || usage.Users != 0 {
				t.Fatalf("失敗した操作の後の使用量=%+v err=%v", usage, err)
			}

			restore()
			if err := run(); err != nil {
				t.Fatalf("やり直し: %v", err)
			}
			if isMember() == tc.member {
				t.Fatalf("やり直しの後の所属=%v, want %v", tc.member, !tc.member)
			}
		})
	}
}

//spec:covers REQ-IDMANAGEMENT-089: パスワードの履歴を書けなければ User を作らず、同じ名前でやり直せること。
func TestCreatingAUserKeepsItsPasswordHistory(t *testing.T) {
	f := newUserRulesFixture(t)
	ctx := testing_tenant.Default(context.Background())
	create := func() (*userdomain.User, error) {
		return userusecases.CreateUser(ctx, f.deps, userusecases.CreateUserInput{ActorUserID: "admin", PreferredUsername: "alice", Password: "initial-password-9182", Now: userRulesNow})
	}
	restore := refuseWrites(t, "INSERT", "password_history")
	if _, err := create(); err == nil {
		t.Fatal("履歴を書けない作成が成功した")
	}
	if user, err := f.users.FindByUsername(ctx, tenancydomain.DefaultTenantID, "alice"); err != nil || user != nil {
		t.Fatalf("失敗した作成が User を残した: %+v err=%v", user, err)
	}
	restore()
	user, err := create()
	if err != nil {
		t.Fatalf("やり直し: %v", err)
	}
	history, err := authentication.NewPostgresModule(pgstore.DB(t), nil, nil).PasswordHistoryRepo.Recent(ctx, user.ID, 5)
	if err != nil || len(history) != 1 {
		t.Fatalf("history=%v err=%v, want 1", history, err)
	}
}
