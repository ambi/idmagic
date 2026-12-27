package ports

import (
	"context"
	"time"

	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
)

type WAGTrust interface {
	WAGEnabled(context.Context, string) (bool, error)
	VerifyWAG(context.Context, string, string, string, time.Time) (workloaddomain.VerifiedWAG, string, error)
	CommitWAG(context.Context, workloaddomain.VerifiedWAG, time.Time) (workloaddomain.WAGCommitResult, error)
	// WAGTokenCurrent は、発行済みのトークンが記録した発行元と設定バージョンが今も有効かを答える。
	// 対応付けの変更も設定バージョンを進めるので、この照合で反映される。
	WAGTokenCurrent(ctx context.Context, tenantID, providerID string, revision int64) (bool, error)
}
