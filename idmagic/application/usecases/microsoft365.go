package usecases

import (
	"context"
	"errors"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	appports "github.com/ambi/idmagic/idmagic/application/ports"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

type Microsoft365Registration struct {
	ActorID       string
	Protocol      appdomain.ApplicationProtocol
	EntraTenantID string
	Assignments   []AssignApplicationInput
}

func RegisterMicrosoft365(ctx context.Context, register appports.RegisterMicrosoft365, deps AssignmentDeps, in Microsoft365Registration) (string, error) {
	// 割り当ては任意である。登録の時点ではドメインがなく、誰のサインインも変わらない（REQ-APPLICATION-019）。
	// テナント ID の形は入口が確かめるので、空はここまで届かない呼び出しの誤りである。
	if in.EntraTenantID == "" {
		return "", errors.New("missing Entra tenant ID")
	}
	if register == nil {
		return "", errors.New("missing Microsoft 365 registration configuration")
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return "", err
	}
	now := clock.Now()
	tenantID := tenantports.TenantID(ctx)
	app := &appdomain.Application{
		ID: id, TenantID: tenantID, Name: "Microsoft 365", Kind: appdomain.ApplicationFederated,
		Status: appdomain.ApplicationActive, Protocol: &in.Protocol, LaunchURL: "https://www.microsoft365.com/",
		CreatedAt: now, UpdatedAt: now,
	}
	if err := appdomain.ValidateApplication(app); err != nil {
		return "", err
	}
	assignments := make([]*appdomain.ApplicationAssignment, 0, len(in.Assignments))
	bySubject := make(map[appports.SubjectRef]appdomain.AssignmentVisibility)
	for _, input := range in.Assignments {
		input.ApplicationID = id
		input.Now = now
		assignment, err := prepareApplicationAssignment(ctx, deps.SubjectDirectory, tenantID, input)
		if err != nil {
			return "", err
		}
		subject := appports.SubjectRef{Type: assignment.SubjectType, ID: assignment.SubjectID}
		if visibility, exists := bySubject[subject]; exists {
			if visibility != assignment.Visibility {
				return "", ErrInvalidVisibility
			}
			continue
		}
		bySubject[subject] = assignment.Visibility
		assignments = append(assignments, assignment)
	}
	err = register(ctx, app, in.EntraTenantID, assignments)
	if quota, ok := errors.AsType[*tenancydomain.QuotaExceededError](err); ok {
		emit(deps.Emit, &tenancydomain.QuotaExceeded{At: now, TenantID: tenantID, Resource: quota.Resource, HardLimit: true})
	}
	if err != nil {
		return "", err
	}
	emit(deps.Emit, &appdomain.ApplicationCreated{At: now, TenantID: tenantID, ActorUserID: in.ActorID, ApplicationID: id})
	for _, assignment := range assignments {
		emitApplicationAssignment(ctx, deps, in.ActorID, assignment)
	}
	return id, nil
}
