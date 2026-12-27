package usecases

import (
	"context"
	"errors"
	"time"

	agentports "github.com/ambi/idmagic/idmagic/idmanagement/agent/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadports "github.com/ambi/idmagic/idmagic/workloadidentity/internal/ports"
)

var (
	ErrWAGProviderNotFound         = errors.New("wag: provider not found")
	ErrWAGAgentLinkNotFound        = errors.New("wag: agent link not found")
	ErrWAGAgentLinkAgentNotFound   = errors.New("wag: linked agent not found")
	ErrWAGAgentLinkNothingToUpdate = errors.New("wag: agent link update has no fields")
)

// WAGAgentLinks は、管理者による WAG の外部主体と Agent の対応付けの操作である (REQ-WORKLOADIDENTITY-028)。
type WAGAgentLinks struct {
	Store  workloadports.WAGRepository
	Agents agentports.AgentRepository
	Emit   func(spec.DomainEvent)
}

type WAGAgentLinkInput struct {
	ProviderID string
	AgentID    string
	Subject    *string
	Claims     *[]workloaddomain.WAGClaimMatch
}

func (s WAGAgentLinks) List(ctx context.Context, tenantID, providerID, agentID string) ([]workloaddomain.WAGAgentLink, error) {
	return s.Store.ListLinks(ctx, tenantID, workloadports.WAGAgentLinkFilter{ProviderID: providerID, AgentID: agentID})
}

func (s WAGAgentLinks) Create(ctx context.Context, tenantID string, in WAGAgentLinkInput, now time.Time) (*workloaddomain.WAGAgentLink, error) {
	link, err := workloaddomain.NewWAGAgentLink(in.Subject, in.Claims)
	if err != nil {
		return nil, err
	}
	provider, err := s.Store.Find(ctx, tenantID, in.ProviderID)
	if err != nil {
		return nil, err
	}
	if provider == nil {
		return nil, ErrWAGProviderNotFound
	}
	if err := s.requireAgent(ctx, tenantID, in.AgentID); err != nil {
		return nil, err
	}
	id, err := spec.NewUUIDv4()
	if err != nil {
		return nil, err
	}
	link.ID, link.TenantID, link.ProviderID, link.AgentID = id, tenantID, provider.ID, in.AgentID
	link.CreatedAt, link.UpdatedAt = now, now
	found, err := s.Store.CreateLink(ctx, link)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, ErrWAGProviderNotFound
	}
	emit(s.Emit, &workloaddomain.WAGAgentLinkCreated{At: now, TenantID: tenantID, ProviderID: link.ProviderID, AgentLinkID: link.ID, AgentID: link.AgentID})
	return &link, nil
}

func (s WAGAgentLinks) Update(ctx context.Context, tenantID, id string, agentID *string, enabled *bool, now time.Time) (*workloaddomain.WAGAgentLink, error) {
	if agentID == nil && enabled == nil {
		return nil, ErrWAGAgentLinkNothingToUpdate
	}
	if agentID != nil {
		if err := s.requireAgent(ctx, tenantID, *agentID); err != nil {
			return nil, err
		}
	}
	link, err := s.Store.UpdateLink(ctx, tenantID, id, workloadports.WAGAgentLinkUpdate{AgentID: agentID, Enabled: enabled}, now)
	if err != nil {
		return nil, err
	}
	if link == nil {
		return nil, ErrWAGAgentLinkNotFound
	}
	emit(s.Emit, &workloaddomain.WAGAgentLinkUpdated{
		At: now, TenantID: tenantID, ProviderID: link.ProviderID, AgentLinkID: link.ID, AgentID: link.AgentID, Enabled: link.Enabled,
	})
	return link, nil
}

func (s WAGAgentLinks) Delete(ctx context.Context, tenantID, id string, now time.Time) error {
	link, err := s.Store.DeleteLink(ctx, tenantID, id)
	if err != nil {
		return err
	}
	if link == nil {
		return ErrWAGAgentLinkNotFound
	}
	emit(s.Emit, &workloaddomain.WAGAgentLinkDeleted{At: now, TenantID: tenantID, ProviderID: link.ProviderID, AgentLinkID: link.ID, AgentID: link.AgentID})
	return nil
}

func (s WAGAgentLinks) requireAgent(ctx context.Context, tenantID, agentID string) error {
	if agentID == "" || s.Agents == nil {
		return ErrWAGAgentLinkAgentNotFound
	}
	agent, err := s.Agents.FindByID(ctx, tenantID, agentID)
	if err != nil {
		return err
	}
	if agent == nil {
		return ErrWAGAgentLinkAgentNotFound
	}
	return nil
}
