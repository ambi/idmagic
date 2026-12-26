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
	// WAGTokenCurrent は、発行済みのトークンが記録した発行元、発行ポリシーと設定バージョンが今も有効かを答える。
	WAGTokenCurrent(ctx context.Context, tenantID, providerID, policyID string, revision int64) (bool, error)
}
