package sourcing

import (
	"context"
	"time"

	userports "github.com/ambi/idmagic/idmagic/idmanagement/user/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	directorydomain "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/domain"
	directoryusecases "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/usecases"
)

// PurgeExpiredPasswordChallenges はプロセス停止で残った配送状態を既存の保持期間の掃除から回収する。
func (m Module) PurgeExpiredPasswordChallenges(ctx context.Context, now time.Time) error {
	if m.passwordChallenges == nil {
		return nil
	}
	return m.passwordChallenges.Sweep(ctx, now)
}

// DelegatedConnectorAvailable reports whether a tenant can use the registered Connector for password verification.
func (m Module) DelegatedConnectorAvailable(ctx context.Context, tenantID, connectorID string) (bool, error) {
	if m.connectors == nil || !sharedpg.IsUUIDText(connectorID) {
		return false, nil
	}
	c, err := m.connectors.Find(ctx, tenantID, connectorID)
	return c != nil && c.Status == directorydomain.StatusActive && c.DelegatedAuthentication, err
}

// ResolveKerberosUser は信頼設定が指定した Active な Connector の SID 対応を検索する。
func (m Module) ResolveKerberosUser(ctx context.Context, tenantID, connectorID, sid string) (string, error) {
	if m.connectors == nil || !sharedpg.IsUUIDText(connectorID) || !directorydomain.ValidADObjectSID(sid) {
		return "", nil
	}
	c, err := m.connectors.Find(ctx, tenantID, connectorID)
	if err != nil || c == nil || c.Status != directorydomain.StatusActive {
		return "", err
	}
	return m.correlations.FindUserBySID(ctx, tenantID, connectorID, sid)
}

// PasswordDelegation は配送と取り込み元の選択を一つの公開操作群に閉じる。
// ルート列挙のゼロ値だけは未構築であり、本番の両コンストラクターは保存先を必須にする。
func (m Module) PasswordDelegation(users userports.UserRepository) *directoryusecases.Delegation {
	if m.connectors == nil {
		return nil
	}
	return &directoryusecases.Delegation{Service: directoryusecases.New(m.connectors, nil, nil), Correlations: m.correlations, Challenges: m.passwordChallenges, Locks: m.runs, Users: users, ScimRefs: m.ScimRepo, Now: clock.Now}
}
