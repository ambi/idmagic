package usecases

import (
	"context"
	"errors"
	"slices"
	"time"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	appports "github.com/ambi/idmagic/backend/application/ports"
	"github.com/ambi/idmagic/backend/shared/spec"
	tenancydomain "github.com/ambi/idmagic/backend/tenancy/domain"
	tenantports "github.com/ambi/idmagic/backend/tenancy/ports"
)

type Microsoft365Registration struct {
	ActorID     string
	Protocol    appdomain.ApplicationProtocol
	Domains     []string
	Assignments []AssignApplicationInput
}

func RegisterMicrosoft365(ctx context.Context, register appports.RegisterMicrosoft365, deps AssignmentDeps, in Microsoft365Registration) (string, bool, error) {
	if len(in.Domains) == 0 || len(in.Assignments) == 0 {
		return "", false, ErrSubjectRequired
	}
	if register == nil {
		return "", false, errors.New("missing Microsoft 365 registration configuration")
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return "", false, err
	}
	now := time.Now().UTC()
	tenantID := tenantports.TenantID(ctx)
	app := &appdomain.Application{
		ID: id, TenantID: tenantID, Name: "Microsoft 365", Kind: appdomain.ApplicationFederated,
		Status: appdomain.ApplicationActive, Protocol: &in.Protocol, LaunchURL: "https://www.microsoft365.com/",
		CreatedAt: now, UpdatedAt: now,
	}
	if err := appdomain.ValidateApplication(app); err != nil {
		return "", false, err
	}
	assignments := make([]*appdomain.ApplicationAssignment, 0, len(in.Assignments))
	bySubject := make(map[appports.SubjectRef]appdomain.AssignmentVisibility)
	for _, input := range in.Assignments {
		input.ApplicationID = id
		input.Now = now
		assignment, err := prepareApplicationAssignment(ctx, deps.SubjectDirectory, tenantID, input)
		if err != nil {
			return "", false, err
		}
		subject := appports.SubjectRef{Type: assignment.SubjectType, ID: assignment.SubjectID}
		if visibility, exists := bySubject[subject]; exists {
			if visibility != assignment.Visibility {
				return "", false, ErrInvalidVisibility
			}
			continue
		}
		bySubject[subject] = assignment.Visibility
		assignments = append(assignments, assignment)
	}
	domains := slices.Clone(in.Domains)
	slices.Sort(domains)
	applicationID, err := register(ctx, app, domains, assignments)
	if quota, ok := errors.AsType[*tenancydomain.QuotaExceededError](err); ok {
		emit(deps.Emit, &tenancydomain.QuotaExceeded{At: now, TenantID: tenantID, Resource: quota.Resource, HardLimit: true})
	}
	if err != nil {
		return "", false, err
	}
	if applicationID != id {
		return applicationID, false, nil
	}
	emit(deps.Emit, &appdomain.ApplicationCreated{At: now, TenantID: tenantID, ActorUserID: in.ActorID, ApplicationID: id})
	for _, assignment := range assignments {
		emitApplicationAssignment(ctx, deps, in.ActorID, assignment)
	}
	return id, true, nil
}
