package usecases_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ambi/idmagic/idmagic/authentication"
	pgstore "github.com/ambi/idmagic/idmagic/idmanagement/internal/testing_pgstore"
	userusecases "github.com/ambi/idmagic/idmagic/idmanagement/internal/user/usecases"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/security/testing_passwords"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/ambi/idmagic/idmagic/tenancy/testing_tenant"
)

// 利用者名が空、またはメールアドレスが不正な作成と更新は、入力の拒否として返し、何も保存しない。
func TestUserWritesRejectInvalidInputWithoutSaving(t *testing.T) {
	ctx := testing_tenant.Default(context.Background())
	repo := pgstore.NewUserRepository(t)
	now := time.Now().UTC().Truncate(time.Microsecond)
	repo.Seed(&userdomain.User{
		ID: pgstore.ID("bob"), PreferredUsername: "bob", PasswordHash: "hash", CreatedAt: now, UpdatedAt: now,
	})
	deps := userusecases.AdminUserDeps{
		Revocation:              ignoreRevocation{},
		ValidateInitialPassword: authentication.ValidateInitialPassword,
		UserRepo:                repo, PasswordHasher: testing_passwords.NewHasher(),
	}
	badEmail := "not-an-email"
	for name, tc := range map[string]struct {
		username string
		email    *string
		want     error
	}{
		"空の利用者名":     {" ", nil, userusecases.ErrInvalidUsername},
		"不正なメールアドレス": {"carol", &badEmail, userusecases.ErrInvalidEmail},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := userusecases.CreateUser(ctx, deps, userusecases.CreateUserInput{
				PreferredUsername: tc.username, Email: tc.email, Password: "initial-password-9182",
			})
			if !errors.Is(err, tc.want) {
				t.Fatalf("create error=%v, want %v", err, tc.want)
			}
			if saved, err := repo.FindByUsername(ctx, tenancydomain.DefaultTenantID, "carol"); err != nil || saved != nil {
				t.Fatalf("saved=%v err=%v", saved, err)
			}
			_, err = userusecases.UpdateUser(ctx, deps, userusecases.UpdateUserInput{
				Sub: pgstore.ID("bob"), PreferredUsername: &tc.username, Email: tc.email, Now: now.Add(time.Minute),
			})
			if !errors.Is(err, tc.want) {
				t.Fatalf("update error=%v, want %v", err, tc.want)
			}
			stored, err := repo.FindBySub(ctx, pgstore.ID("bob"))
			if err != nil || stored.PreferredUsername != "bob" || stored.Email != nil || !stored.UpdatedAt.Equal(now) {
				t.Fatalf("stored=%+v err=%v", stored, err)
			}
		})
	}
}
