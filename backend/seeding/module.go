// Package seeding は manifest の準備と contributor の実行を組み立てる。
package seeding

import (
	"context"

	seedingdomain "github.com/ambi/idmagic/backend/seeding/domain"
	seedingpostgres "github.com/ambi/idmagic/backend/seeding/internal/db_postgres"
	"github.com/ambi/idmagic/backend/seeding/internal/manifests_yaml"
	seedingusecases "github.com/ambi/idmagic/backend/seeding/internal/usecases"
	"github.com/jackc/pgx/v5/pgxpool"
)

func PostgresRequestLock(pool *pgxpool.Pool) func(context.Context, seedingdomain.Request, func(context.Context) error) error {
	return func(ctx context.Context, request seedingdomain.Request, apply func(context.Context) error) error {
		return seedingpostgres.WithRequestLock(ctx, pool, request, apply)
	}
}

type (
	MaterializedManifest = seedingusecases.MaterializedManifest
	ResourceDependencies = seedingusecases.ResourceDependencies
	ResourceCommands     = seedingusecases.ResourceCommands
	TenantLookup         = seedingusecases.TenantLookup
	ExportDependencies   = seedingusecases.ExportDependencies
)

func NewContributor(deps ResourceDependencies, commands ResourceCommands, manifest MaterializedManifest) (seedingusecases.Contributor, error) {
	return seedingusecases.NewContributor(deps, commands, manifest)
}

func LocateDefaultPath(profile seedingdomain.Profile) (string, error) {
	return manifests_yaml.LocateDefaultPath(profile)
}

// Prepare はマニフェストを読み、configuration の書き込み先を解決してから、シークレットを解決する。
// 返す要求は、書き込み先のテナントの ID を解決したものである。
func Prepare(ctx context.Context, request seedingdomain.Request, secretRoot string, getenv func(string) string, tenants TenantLookup) (seedingdomain.Request, MaterializedManifest, error) {
	if err := request.Validate(); err != nil {
		return request, MaterializedManifest{}, err
	}
	path := request.ManifestPath
	if path == "" {
		var err error
		path, err = LocateDefaultPath(request.Profile)
		if err != nil {
			return request, MaterializedManifest{}, err
		}
	}
	manifest, err := manifests_yaml.Load(path)
	if err != nil {
		return request, MaterializedManifest{}, err
	}
	if err := manifest.ValidateForRequest(request); err != nil {
		return request, MaterializedManifest{}, err
	}
	request, err = seedingusecases.ResolveConfigurationTarget(ctx, request, manifest, tenants)
	if err != nil {
		return request, MaterializedManifest{}, err
	}
	materialized, err := seedingusecases.MaterializeManifest(request, manifest, manifests_yaml.SecretResolver{
		SecretRoot: secretRoot,
		Getenv:     getenv,
	})
	return request, materialized, err
}

// ExportConfiguration は realm のテナントの構成を構成マニフェストの YAML にする (REQ-SEEDING-014)。
func ExportConfiguration(ctx context.Context, realm string, deps ExportDependencies) ([]byte, seedingdomain.ExportReport, error) {
	manifest, report, err := seedingusecases.ExportConfiguration(ctx, realm, deps)
	if err != nil {
		return nil, seedingdomain.ExportReport{}, err
	}
	encoded, err := manifests_yaml.Encode(manifest)
	return encoded, report, err
}

func Run(ctx context.Context, request seedingdomain.Request, contributor seedingusecases.Contributor) (seedingdomain.Plan, error) {
	return seedingusecases.Run(ctx, request, contributor)
}
