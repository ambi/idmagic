package db_memory

import (
	"cmp"
	"context"
	"slices"
	"sync"

	directoryports "github.com/ambi/idmagic/backend/sourcing/directory/ports"
	directoryinternalports "github.com/ambi/idmagic/backend/sourcing/internal/directory/ports"
)

// GroupCorrelationRepository は Connector ごとの Group の対応をメモリに保存する。
type GroupCorrelationRepository struct {
	mu           sync.Mutex
	correlations map[correlationKey]directoryports.GroupCorrelation
}

var (
	_ directoryinternalports.GroupCorrelationRepository = (*GroupCorrelationRepository)(nil)
	_ directoryports.GroupCorrelationWriter             = (*GroupCorrelationRepository)(nil)
)

func NewGroupCorrelationRepository() *GroupCorrelationRepository {
	return &GroupCorrelationRepository{correlations: map[correlationKey]directoryports.GroupCorrelation{}}
}

func (r *GroupCorrelationRepository) SaveGroupCorrelation(_ context.Context, c directoryports.GroupCorrelation) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.correlations[correlationKey{c.TenantID, c.ConnectorID, c.ExternalID}] = c
	return nil
}

func (r *GroupCorrelationRepository) Find(_ context.Context, tenantID, connectorID, externalID string) (*directoryports.GroupCorrelation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.correlations[correlationKey{tenantID, connectorID, externalID}]
	if !ok {
		return nil, nil
	}
	return &c, nil
}

func (r *GroupCorrelationRepository) List(_ context.Context, tenantID, connectorID string) ([]directoryports.GroupCorrelation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var result []directoryports.GroupCorrelation
	for k, c := range r.correlations {
		if k.tenantID == tenantID && k.connectorID == connectorID {
			result = append(result, c)
		}
	}
	slices.SortFunc(result, func(a, b directoryports.GroupCorrelation) int { return cmp.Compare(a.ExternalID, b.ExternalID) })
	return result, nil
}

func (r *GroupCorrelationRepository) MarkSeen(_ context.Context, tenantID, connectorID, externalID, runID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := correlationKey{tenantID, connectorID, externalID}
	if c, ok := r.correlations[k]; ok {
		c.LastSeenRunID = runID
		r.correlations[k] = c
	}
	return nil
}

func (r *GroupCorrelationRepository) Delete(_ context.Context, tenantID, connectorID, externalID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.correlations, correlationKey{tenantID, connectorID, externalID})
	return nil
}

func (r *GroupCorrelationRepository) CorrelatedGroupIDs(_ context.Context, tenantID string, groupIDs []string) (map[string]bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := map[string]bool{}
	for k, c := range r.correlations {
		if k.tenantID == tenantID && slices.Contains(groupIDs, c.GroupID) {
			result[c.GroupID] = true
		}
	}
	return result, nil
}
