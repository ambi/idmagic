package bootstrap

import (
	"context"
	"errors"
	"os"
	"time"

	oauthdomain "github.com/ambi/idmagic/backend/oauth2/domain"
	"github.com/ambi/idmagic/backend/seeding"
	seedingdomain "github.com/ambi/idmagic/backend/seeding/domain"
	"github.com/ambi/idmagic/backend/shared/logging"
	"github.com/ambi/idmagic/backend/shared/security/passwords_argon2id"
	"github.com/ambi/idmagic/backend/shared/spec"
)

// Seed は環境のシークレットの提供元と各所有者の保存先を Seeding に結ぶ。
func Seed(ctx context.Context, deps *Dependencies, request seedingdomain.Request, secretRoot string) (seedingdomain.Plan, error) {
	request, materialized, err := seeding.Prepare(ctx, request, secretRoot, os.Getenv, deps.Tenancy.TenantRepo)
	if err != nil {
		return seedingdomain.Plan{}, err
	}
	if deps.Tenancy.QuotaRepo == nil || deps.OAuth2.EventSink == nil || deps.Audit.AuditEventRepo == nil || deps.SeedRequestLock == nil {
		return seedingdomain.Plan{}, errors.New("seed quota, event, audit and lock dependencies are required")
	}
	seedDeps := *deps
	if seedDeps.Authentication.PasswordHasher == nil {
		seedDeps.Authentication.PasswordHasher = passwords_argon2id.NewArgon2idPasswordHasher()
	}
	emit := seedDeps.NewEmitFunc(logging.Default()) //nolint:contextcheck // 起動時の配線。監査と通知は操作の終了後にも記録する。
	// 初期データは User と Group を作るだけで、止めるイベントを発行しないので、失効の反応器を通さない。
	audit := func(event spec.DomainEvent) error { emit(event); return nil }
	commands := seedCommands{deps: &seedDeps, identities: seedIdentityCommands(&seedDeps, audit), emit: emit}
	contributor, err := seeding.NewContributor(seeding.ResourceDependencies{
		ClientRepo: deps.OAuth2.ClientRepo,
		UserRepo:   deps.IdManagement.UserRepo, GroupRepo: deps.IdManagement.GroupRepo,
		MfaFactorRepo: deps.Authentication.MfaFactorRepo, PasswordHistoryRepo: deps.Authentication.PasswordHistoryRepo,
		AuthzDetailTypeRepo: deps.OAuth2.AuthzDetailTypeRepo,
		RPRepo:              deps.WsFederation.RPRepo, SPRepo: deps.Saml.SPRepo,
		Applications: deps.Application.Repo, AssignmentRepo: deps.Application.AssignmentRepo,
		Hasher: seedDeps.Authentication.PasswordHasher,
	}, commands, materialized)
	if err != nil {
		return seedingdomain.Plan{}, err
	}
	if request.Mode == seedingdomain.ModeApply {
		var plan seedingdomain.Plan
		err := deps.SeedRequestLock(ctx, request, func(ctx context.Context) error {
			var runErr error
			plan, runErr = seeding.Run(ctx, request, contributor)
			return runErr
		})
		return plan, err
	}
	return seeding.Run(ctx, request, contributor)
}

// ExportConfiguration は realm のテナントの構成を構成マニフェストの YAML にする。書き込まない。
func ExportConfiguration(ctx context.Context, deps *Dependencies, realm string) ([]byte, seedingdomain.ExportReport, error) {
	return seeding.ExportConfiguration(ctx, realm, seeding.ExportDependencies{
		Tenants: deps.Tenancy.TenantRepo, Applications: deps.Application.Repo,
		ClientRepo: deps.OAuth2.ClientRepo, SPRepo: deps.Saml.SPRepo, RPRepo: deps.WsFederation.RPRepo,
	})
}

// 既存のパッケージ内テストが使う名前を保ち、判断は Seeding に委ねる。
func firstPartyClients(seeds []seedingdomain.FirstPartyClientSeed, redirectURIs []string, now time.Time) []*oauthdomain.OAuth2Client {
	return seedingdomain.FirstPartyClients(seeds, redirectURIs, now)
}

func sameClient(actual, desired *oauthdomain.OAuth2Client) bool {
	return seedingdomain.SameFirstPartyClient(actual, desired)
}
