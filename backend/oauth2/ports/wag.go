package ports

import (
	"context"
	"time"

	workloaddomain "github.com/ambi/idmagic/backend/workloadidentity/domain"
)

type WAGTrust interface {
	WAGEnabled(context.Context, string) (bool, error)
	VerifyWAG(context.Context, string, string, string, time.Time) (workloaddomain.VerifiedWAG, string, error)
	CommitWAG(context.Context, workloaddomain.VerifiedWAG, time.Time) (workloaddomain.WAGCommitResult, error)
}
