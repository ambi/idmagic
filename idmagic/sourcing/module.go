// Package sourcing は Sourcing モジュールの DI 組立を所有する。
// source slice は scim (SCIM 2.0 server) と directory (Directory Connector) である。source 非依存の
// コアは、二つの source に実在する共通点が判明した時点で切り出す (決定 3・4)。
package sourcing

import (
	"context"
	"errors"
	"time"

	apitokenports "github.com/ambi/idmagic/idmagic/apitoken/ports"
	groupports "github.com/ambi/idmagic/idmagic/idmanagement/group/ports"
	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	support "github.com/ambi/idmagic/idmagic/shared/http/support_http"
	"github.com/ambi/idmagic/idmagic/shared/security/tokens_jose"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	directoryports "github.com/ambi/idmagic/idmagic/sourcing/directory/ports"
	directoryhttp "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/handlers_http"
	directoryinternalports "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/ports"
	directoryusecases "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/usecases"
	scimhttp "github.com/ambi/idmagic/idmagic/sourcing/internal/scim/handlers_http"
	scimusecases "github.com/ambi/idmagic/idmagic/sourcing/internal/scim/usecases"
	scimports "github.com/ambi/idmagic/idmagic/sourcing/scim/ports"

	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
)

type Module struct {
	ScimRepo scimports.ScimRepository
	Writes   scimports.IdentityWrites
	begin    func(context.Context) (pgx.Tx, error)
	// UserLifecycle は、SCIM が User を止める、削除を予約するときに通す IdManagement の操作である。
	// イベントの出力先が決まった後で、組み立ての地点が設定する。
	UserLifecycle scimports.UserLifecycle
	// DirectoryWrites と DirectoryUserLifecycle は、Directory Connector の取り込みが通す
	// IdManagement の操作である。actor を directory_connector にして組み立て地点が設定する。
	DirectoryWrites        directoryports.IdentityWrites
	DirectoryUserLifecycle directoryports.UserLifecycle
	UserAttributeSchemas   userports.TenantUserAttributeSchemaRepository
	PasswordDiagnosticGate directoryports.PasswordDiagnosticGate
	connectors             directoryinternalports.ConnectorRepository
	correlations           directoryinternalports.CorrelationRepository
	groupCorrelations      directoryinternalports.GroupCorrelationRepository
	// memoryCorrelations と memoryGroupCorrelations は、トランザクションを持たないメモリ構成で
	// 対応を保存する先である。
	memoryCorrelations      directoryports.CorrelationWriter
	memoryGroupCorrelations directoryports.GroupCorrelationWriter
	runs                    directoryinternalports.IngestionRunRepository
	passwordChallenges      directoryinternalports.PasswordChallengeStore
}

// Register は SCIM と Directory Connector の経路を登録する。replay は Connector の JWT の
// jti を記録する共有の保存先で、Sourcing の用途の接頭辞を付けて使う。
func (m Module) Register(g *echo.Group, deps support.Deps, authenticator *support.Authenticator,
	userRepo userports.UserRepository, groupRepo groupports.GroupRepository, emit func(spec.DomainEvent),
	apiTokenAuthenticator apitokenports.Authenticator, replay tokens_jose.ReplayStore,
) {
	scim := scimusecases.NewUsecases(m.ScimRepo, userRepo, groupRepo, m.UserLifecycle, emit, m.Writes)
	if m.connectors != nil {
		scim.SourceSettings = m.scimSourceSettings
		scim.SourceLock = func(ctx context.Context, tenantID string, apply func() error) error {
			err := m.runs.WithConnectorLock(ctx, tenantID, "password-configuration", apply)
			if errors.Is(err, directoryinternalports.ErrRunBusy) {
				return scimports.ErrSourceConflict
			}
			return err
		}
	}
	scimhttp.RegisterRoutes(g, scimhttp.Deps{
		Deps: deps, Authenticator: authenticator,
		Usecases:              scim,
		ApiTokenAuthenticator: apiTokenAuthenticator,
	})
	// ルート列挙は依存のないゼロ値で呼ぶので、経路の登録と実行用の構築を分ける。
	var ingestion *directoryusecases.Ingestion
	if m.connectors != nil && emit != nil {
		ingestion = directoryusecases.NewIngestion(directoryusecases.IngestionDeps{
			Connectors: m.connectors, Emit: emit, Runs: m.runs, Correlations: m.correlations, Users: userRepo,
			Schemas:           m.UserAttributeSchemas,
			GroupCorrelations: m.groupCorrelations, Groups: groupRepo,
			Writes: m.DirectoryWrites, Lifecycle: m.DirectoryUserLifecycle,
		})
	}
	directoryhttp.RegisterRoutes(g, directoryhttp.Deps{
		Deps: deps, Authenticator: authenticator,
		Service:        directoryusecases.New(m.connectors, prefixedReplay{replay}, emit),
		Ingestion:      ingestion,
		Delegation:     m.PasswordDelegation(userRepo),
		DiagnosticGate: m.PasswordDiagnosticGate,
		Users:          userRepo,
		Schemas:        m.UserAttributeSchemas,
	})
}

func (m Module) scimSourceSettings(ctx context.Context, tenantID, tokenID string) (string, bool, error) {
	connectors, err := m.connectors.List(ctx, tenantID)
	if err != nil {
		return "", false, err
	}
	for _, connector := range connectors {
		if connector.ScimSourceTokenID != "" && connector.ScimSourceTokenID == tokenID {
			return connector.ScimUPNAttribute, true, nil
		}
	}
	return "", false, nil
}

// prefixedReplay は、Connector の jti を、同じ保存先を使うほかの用途の jti と分ける。
type prefixedReplay struct{ store tokens_jose.ReplayStore }

func (p prefixedReplay) RecordIfNew(ctx context.Context, jti string, windowSeconds int, now time.Time) (bool, error) {
	if p.store == nil {
		return false, errReplayStoreMissing
	}
	return p.store.RecordIfNew(ctx, "directory_connector:"+jti, windowSeconds, now)
}

var errReplayStoreMissing = errors.New("sourcing: the directory connector replay store is not configured")
