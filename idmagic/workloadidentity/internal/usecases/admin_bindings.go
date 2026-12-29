// 管理者向け AgentWorkloadBinding ライフサイクル操作。SCL WorkloadIdentity
// モジュールが所有する admin インターフェース群: ListAgentWorkloadBindings /
// CreateAgentWorkloadBinding / DisableAgentWorkloadBinding /
// EnableAgentWorkloadBinding / DeleteAgentWorkloadBinding。
package usecases

import (
	"context"
	"errors"
	"strings"
	"time"

	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
)

// AdminAgentWorkloadBindingDeps extends AdminWorkloadIdentityDeps with the
// AgentRepository needed to validate that agent_id stays tenant-local
// (WorkloadIdentityReferencesStayTenantLocal).
type AdminAgentWorkloadBindingDeps struct {
	AdminWorkloadIdentityDeps
	AgentRepo agentports.AgentRepository
}

func ListAgentWorkloadBindings(ctx context.Context, deps AdminAgentWorkloadBindingDeps, trustBundleID string) ([]*workloaddomain.AgentWorkloadBinding, error) {
	tenantID := tenantports.TenantID(ctx)
	bundle, err := deps.TrustBundleRepo.FindByID(ctx, tenantID, trustBundleID)
	if err != nil {
		return nil, err
	}
	if bundle == nil {
		return nil, ErrTrustBundleNotFound
	}
	return deps.BindingRepo.ListByTrustBundle(ctx, tenantID, trustBundleID)
}

type CreateAgentWorkloadBindingInput struct {
	SubjectPattern string
	AgentID        string
}

// CreateAgentWorkloadBinding は WorkloadTrustBundle 配下に binding を作成する。
// agent_id は同一テナントの既存 Agent でなければならず、subject_pattern は同一
// trust_bundle_id 内で完全重複を許さない (ambiguous match の runtime 判定は
// domain.MatchAgent が別途担う)。
func CreateAgentWorkloadBinding(ctx context.Context, deps AdminAgentWorkloadBindingDeps, trustBundleID string, in CreateAgentWorkloadBindingInput, now time.Time) (*workloaddomain.AgentWorkloadBinding, error) {
	tenantID := tenantports.TenantID(ctx)
	bundle, err := deps.TrustBundleRepo.FindByID(ctx, tenantID, trustBundleID)
	if err != nil {
		return nil, err
	}
	if bundle == nil {
		return nil, ErrTrustBundleNotFound
	}
	pattern := strings.TrimSpace(in.SubjectPattern)
	if pattern == "" {
		return nil, ErrBindingSubjectPatternEmpty
	}
	if !workloaddomain.ValidSubjectPattern(pattern) {
		return nil, ErrBindingInvalidInput
	}
	agentID := strings.TrimSpace(in.AgentID)
	if agentID == "" {
		return nil, ErrBindingAgentNotFound
	}
	if deps.AgentRepo == nil {
		return nil, ErrBindingAgentNotFound
	}
	agent, err := deps.AgentRepo.FindByID(ctx, tenantID, agentID)
	if err != nil {
		return nil, err
	}
	if agent == nil {
		return nil, ErrBindingAgentNotFound
	}
	existing, err := deps.BindingRepo.ListByTrustBundle(ctx, tenantID, trustBundleID)
	if err != nil {
		return nil, err
	}
	for _, b := range existing {
		if b.SubjectPattern == pattern {
			return nil, ErrBindingSubjectPatternExists
		}
	}
	id, err := workloaddomain.NewAgentWorkloadBindingID()
	if err != nil {
		return nil, err
	}
	binding := &workloaddomain.AgentWorkloadBinding{
		ID: id, TenantID: tenantID, TrustBundleID: trustBundleID, SubjectPattern: pattern,
		AgentID: agentID, Status: workloaddomain.AgentWorkloadBindingStatusEnabled, CreatedAt: now,
	}
	if err := binding.Validate(); err != nil {
		return nil, err
	}
	if err := deps.BindingRepo.Save(ctx, binding); err != nil {
		return nil, err
	}
	emit(deps.Emit, &workloaddomain.AgentWorkloadBindingCreated{
		At: now, TenantID: tenantID, TrustBundleID: trustBundleID, BindingID: binding.ID, AgentID: agentID,
	})
	return binding, nil
}

func DisableAgentWorkloadBinding(ctx context.Context, deps AdminAgentWorkloadBindingDeps, id string, now time.Time) (*workloaddomain.AgentWorkloadBinding, error) {
	return setBindingStatus(ctx, deps, id, workloaddomain.AgentWorkloadBindingStatusDisabled, now)
}

func EnableAgentWorkloadBinding(ctx context.Context, deps AdminAgentWorkloadBindingDeps, id string, now time.Time) (*workloaddomain.AgentWorkloadBinding, error) {
	return setBindingStatus(ctx, deps, id, workloaddomain.AgentWorkloadBindingStatusEnabled, now)
}

func setBindingStatus(ctx context.Context, deps AdminAgentWorkloadBindingDeps, id string, status workloaddomain.AgentWorkloadBindingStatus, now time.Time) (*workloaddomain.AgentWorkloadBinding, error) {
	tenantID := tenantports.TenantID(ctx)
	binding, err := deps.BindingRepo.FindByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if binding == nil {
		return nil, ErrBindingNotFound
	}
	if binding.Status == status {
		return binding, nil
	}
	updated := *binding
	updated.Status = status
	updated.UpdatedAt = &now
	if status == workloaddomain.AgentWorkloadBindingStatusDisabled {
		updated.DisabledAt = &now
	} else {
		updated.DisabledAt = nil
	}
	if err := updated.Validate(); err != nil {
		return nil, err
	}
	if err := deps.BindingRepo.Save(ctx, &updated); err != nil {
		return nil, err
	}
	if status == workloaddomain.AgentWorkloadBindingStatusDisabled {
		emit(deps.Emit, &workloaddomain.AgentWorkloadBindingDisabled{At: now, TenantID: tenantID, BindingID: binding.ID})
	} else {
		emit(deps.Emit, &workloaddomain.AgentWorkloadBindingEnabled{At: now, TenantID: tenantID, BindingID: binding.ID})
	}
	return &updated, nil
}

func DeleteAgentWorkloadBinding(ctx context.Context, deps AdminAgentWorkloadBindingDeps, id string, now time.Time) error {
	tenantID := tenantports.TenantID(ctx)
	binding, err := deps.BindingRepo.FindByID(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if binding == nil {
		return ErrBindingNotFound
	}
	if err := deps.BindingRepo.Delete(ctx, tenantID, id); err != nil {
		return err
	}
	emit(deps.Emit, &workloaddomain.AgentWorkloadBindingDeleted{At: now, TenantID: tenantID, BindingID: id})
	return nil
}

var ErrBindingInvalidInput = errors.New("agent workload binding: invalid input")

type UpdateAgentWorkloadBindingInput struct {
	SubjectPattern *string
	AgentID        *string
}

func UpdateAgentWorkloadBinding(ctx context.Context, deps AdminAgentWorkloadBindingDeps, id string, in UpdateAgentWorkloadBindingInput, now time.Time) (*workloaddomain.AgentWorkloadBinding, error) {
	tenantID := tenantports.TenantID(ctx)
	binding, err := deps.BindingRepo.FindByID(ctx, tenantID, id)
	if err != nil {
		return nil, err
	}
	if binding == nil {
		return nil, ErrBindingNotFound
	}
	if in.SubjectPattern == nil && in.AgentID == nil {
		return binding, nil
	}
	updated := *binding
	if in.SubjectPattern != nil {
		updated.SubjectPattern = strings.TrimSpace(*in.SubjectPattern)
	}
	if in.AgentID != nil {
		updated.AgentID = strings.TrimSpace(*in.AgentID)
	}
	if updated.SubjectPattern == "" {
		return nil, ErrBindingSubjectPatternEmpty
	}
	if !workloaddomain.ValidSubjectPattern(updated.SubjectPattern) {
		return nil, ErrBindingInvalidInput
	}
	if updated.AgentID == "" || deps.AgentRepo == nil {
		return nil, ErrBindingAgentNotFound
	}
	agent, err := deps.AgentRepo.FindByID(ctx, tenantID, updated.AgentID)
	if err != nil {
		return nil, err
	}
	if agent == nil {
		return nil, ErrBindingAgentNotFound
	}
	existing, err := deps.BindingRepo.ListByTrustBundle(ctx, tenantID, binding.TrustBundleID)
	if err != nil {
		return nil, err
	}
	for _, other := range existing {
		if other.ID != id && other.SubjectPattern == updated.SubjectPattern {
			return nil, ErrBindingSubjectPatternExists
		}
	}
	updated.UpdatedAt = &now
	if err := updated.Validate(); err != nil {
		return nil, err
	}
	var pattern, agentID *string
	if in.SubjectPattern != nil {
		pattern = &updated.SubjectPattern
	}
	if in.AgentID != nil {
		agentID = &updated.AgentID
	}
	saved, err := deps.BindingRepo.UpdateMapping(ctx, tenantID, id, pattern, agentID, now)
	if err != nil {
		return nil, err
	}
	if saved == nil {
		return nil, ErrBindingNotFound
	}
	emit(deps.Emit, &workloaddomain.AgentWorkloadBindingUpdated{At: now, TenantID: tenantID, TrustBundleID: binding.TrustBundleID, BindingID: id, AgentID: saved.AgentID})
	return saved, nil
}

type PreviewAgentWorkloadBindingsInput struct {
	Subject          *string
	SubjectPattern   *string
	ExcludeBindingID string
}

type PreviewAgentWorkloadBindingsResult struct {
	Matches          []*workloaddomain.AgentWorkloadBinding
	PossibleOverlaps []*workloaddomain.AgentWorkloadBinding
	CandidateMatches *bool
}

func PreviewAgentWorkloadBindings(ctx context.Context, deps AdminAgentWorkloadBindingDeps, trustBundleID string, in PreviewAgentWorkloadBindingsInput) (*PreviewAgentWorkloadBindingsResult, error) {
	bindings, err := ListAgentWorkloadBindings(ctx, deps, trustBundleID)
	if err != nil {
		return nil, err
	}
	if in.Subject == nil && in.SubjectPattern == nil {
		return nil, ErrBindingInvalidInput
	}
	var pattern string
	if in.SubjectPattern != nil {
		pattern = strings.TrimSpace(*in.SubjectPattern)
		if pattern == "" || !workloaddomain.ValidSubjectPattern(pattern) {
			return nil, ErrBindingInvalidInput
		}
		if err := spec.All(spec.Required("subject_pattern", pattern, spec.Chars(1, spec.LengthDescription))); err != nil {
			return nil, err
		}
	}
	result := &PreviewAgentWorkloadBindingsResult{Matches: []*workloaddomain.AgentWorkloadBinding{}, PossibleOverlaps: []*workloaddomain.AgentWorkloadBinding{}}
	if in.Subject != nil && in.SubjectPattern != nil {
		matched := workloaddomain.MatchesSubject(pattern, *in.Subject)
		result.CandidateMatches = &matched
	}
	for _, binding := range bindings {
		if !binding.IsEnabled() {
			continue
		}
		if in.Subject != nil && workloaddomain.MatchesSubject(binding.SubjectPattern, *in.Subject) {
			result.Matches = append(result.Matches, binding)
		}
		if in.SubjectPattern != nil && binding.ID != in.ExcludeBindingID && (workloaddomain.MatchesSubject(pattern, binding.SubjectPattern) || workloaddomain.MatchesSubject(binding.SubjectPattern, pattern)) {
			result.PossibleOverlaps = append(result.PossibleOverlaps, binding)
		}
	}
	return result, nil
}
