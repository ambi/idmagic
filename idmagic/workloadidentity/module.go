// Package workloadidentity composes the WorkloadIdentity module.
package workloadidentity

import (
	"context"

	workloadports "github.com/ambi/idmagic/idmagic/workloadidentity/internal/ports"
)

// Module holds the dependencies WorkloadIdentity's admin API and the
// composition root (for wiring oauth2's token-exchange grant to
// VerifyWorkloadAttestation) need. Bootstrap assembles these per persistence
// backend (memory / postgres) and passes the Module through.
type Module struct {
	TrustBundleRepo workloadports.WorkloadTrustBundleRepository
	BindingRepo     workloadports.AgentWorkloadBindingRepository
	WAGRepo         workloadports.WAGRepository
	WAGRemoteKeys   WAGRemoteKeys
	jwksFallback    *jwksFallbackMetrics
}

type WAGRemoteKeys struct {
	Discover func(context.Context, string) (string, error)
	Resolve  func(context.Context, string, string) ([]map[string]any, error)
}
