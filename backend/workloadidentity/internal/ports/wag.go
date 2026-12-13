package ports

import (
	"context"
	"time"

	workloaddomain "github.com/ambi/idmagic/backend/workloadidentity/domain"
)

type WAGRepository interface {
	Settings(context.Context, string) (workloaddomain.WAGSettings, error)
	SetEnabled(context.Context, string, bool) (workloaddomain.WAGSettings, error)
	List(context.Context, string) ([]workloaddomain.WAGProvider, error)
	Find(context.Context, string, string) (*workloaddomain.WAGProvider, error)
	FindByIssuer(context.Context, string, string) ([]workloaddomain.WAGProvider, error)
	Create(context.Context, workloaddomain.WAGProvider) error
	Update(context.Context, workloaddomain.WAGProvider) (bool, error)
	CommitRedemption(context.Context, workloaddomain.VerifiedWAG, time.Time) (workloaddomain.WAGCommitResult, error)
}
