package db_memory

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	directoryports "github.com/ambi/idmagic/idmagic/sourcing/directory/ports"
	directorydomain "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/domain"
	directoryinternalports "github.com/ambi/idmagic/idmagic/sourcing/internal/directory/ports"
)

type correlationKey struct{ tenantID, connectorID, externalID string }

// CorrelationRepository は Connector ごとの User の対応をメモリに保存する。
type CorrelationRepository struct {
	mu           sync.Mutex
	correlations map[correlationKey]directoryports.UserCorrelation
}

var (
	_ directoryinternalports.CorrelationRepository = (*CorrelationRepository)(nil)
	_ directoryports.CorrelationWriter             = (*CorrelationRepository)(nil)
)

func NewCorrelationRepository() *CorrelationRepository {
	return &CorrelationRepository{correlations: map[correlationKey]directoryports.UserCorrelation{}}
}

func (r *CorrelationRepository) SaveUserCorrelation(_ context.Context, c directoryports.UserCorrelation) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.correlations[correlationKey{c.TenantID, c.ConnectorID, c.ExternalID}] = c
	return nil
}

func (r *CorrelationRepository) FindByUser(_ context.Context, tenantID, userID string) (*directoryports.UserCorrelation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.correlations {
		if c.TenantID == tenantID && c.UserID == userID {
			return &c, nil
		}
	}
	return nil, nil
}

func (r *CorrelationRepository) Find(_ context.Context, tenantID, connectorID, externalID string) (*directoryports.UserCorrelation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.correlations[correlationKey{tenantID, connectorID, externalID}]
	if !ok {
		return nil, nil
	}
	return &c, nil
}

func (r *CorrelationRepository) MarkSeen(_ context.Context, tenantID, connectorID, externalID, runID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := correlationKey{tenantID, connectorID, externalID}
	if c, ok := r.correlations[k]; ok {
		c.LastSeenRunID = runID
		r.correlations[k] = c
	}
	return nil
}

func (r *CorrelationRepository) FindUserBySID(_ context.Context, tenantID, connectorID, sid string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var userID string
	for _, c := range r.correlations {
		if c.TenantID == tenantID && c.ConnectorID == connectorID && sid != "" && c.ADObjectSID == sid {
			if userID != "" {
				return "", nil
			}
			userID = c.UserID
		}
	}
	return userID, nil
}

func (r *CorrelationRepository) SetADObjectSID(_ context.Context, tenantID, connectorID, externalID, sid string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := correlationKey{tenantID, connectorID, externalID}
	if c, ok := r.correlations[k]; ok {
		c.ADObjectSID = sid
		r.correlations[k] = c
	}
	return nil
}

func (r *CorrelationRepository) List(_ context.Context, tenantID, connectorID string) ([]directoryports.UserCorrelation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var result []directoryports.UserCorrelation
	for k, c := range r.correlations {
		if k.tenantID == tenantID && k.connectorID == connectorID {
			result = append(result, c)
		}
	}
	slices.SortFunc(result, func(a, b directoryports.UserCorrelation) int { return cmp.Compare(a.ExternalID, b.ExternalID) })
	return result, nil
}

func (r *CorrelationRepository) ListNotSeenIn(ctx context.Context, tenantID, connectorID, runID string) ([]directoryports.UserCorrelation, error) {
	all, err := r.List(ctx, tenantID, connectorID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(all, func(c directoryports.UserCorrelation) bool { return c.LastSeenRunID == runID }), nil
}

func (r *CorrelationRepository) CorrelatedUserIDs(_ context.Context, tenantID string, userIDs []string) (map[string]bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := map[string]bool{}
	for k, c := range r.correlations {
		if k.tenantID == tenantID && slices.Contains(userIDs, c.UserID) {
			result[c.UserID] = true
		}
	}
	return result, nil
}

type runKey struct{ tenantID, runID string }

// IngestionRunRepository は取り込みの実行とバッチをメモリに保存する。
type IngestionRunRepository struct {
	operationLocks map[key]*sync.Mutex
	mu             sync.Mutex
	runs           map[runKey]directorydomain.IngestionRun
	batches        map[runKey][]directorydomain.IngestionBatch
	groupMembers   map[groupMembersKey]map[string]bool
}

type groupMembersKey struct{ tenantID, runID, groupExternalID string }

func (r *IngestionRunRepository) RecordGroupMembers(_ context.Context, tenantID, runID, groupExternalID string, members []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.groupMembers == nil {
		r.groupMembers = map[groupMembersKey]map[string]bool{}
	}
	k := groupMembersKey{tenantID, runID, groupExternalID}
	if r.groupMembers[k] == nil {
		r.groupMembers[k] = map[string]bool{}
	}
	for _, member := range members {
		r.groupMembers[k][member] = true
	}
	return nil
}

func (r *IngestionRunRepository) GroupMembers(_ context.Context, tenantID, runID, groupExternalID string) (map[string]bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := map[string]bool{}
	for member := range r.groupMembers[groupMembersKey{tenantID, runID, groupExternalID}] {
		result[member] = true
	}
	return result, nil
}

var _ directoryinternalports.IngestionRunRepository = (*IngestionRunRepository)(nil)

func NewIngestionRunRepository() *IngestionRunRepository {
	return &IngestionRunRepository{runs: map[runKey]directorydomain.IngestionRun{}, batches: map[runKey][]directorydomain.IngestionBatch{}}
}

func (r *IngestionRunRepository) Start(_ context.Context, run directorydomain.IngestionRun) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.runs {
		if existing.TenantID == run.TenantID && existing.ConnectorID == run.ConnectorID && existing.Status == directorydomain.RunApplying {
			return directoryinternalports.ErrRunBusy
		}
	}
	for k, existing := range r.runs {
		if existing.TenantID == run.TenantID && existing.ConnectorID == run.ConnectorID && (existing.Status == directorydomain.RunRunning || existing.Status == directorydomain.RunAwaitingApproval) {
			existing.Status = directorydomain.RunSuperseded
			r.runs[k] = existing
		}
	}
	r.runs[runKey{run.TenantID, run.ID}] = run
	return nil
}

func (r *IngestionRunRepository) Find(_ context.Context, tenantID, connectorID, runID string) (*directorydomain.IngestionRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	run, ok := r.runs[runKey{tenantID, runID}]
	if !ok || run.ConnectorID != connectorID {
		return nil, nil
	}
	return new(cloneRun(run)), nil
}

func (r *IngestionRunRepository) List(_ context.Context, tenantID, connectorID string, limit int) ([]directorydomain.IngestionRun, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	result := []directorydomain.IngestionRun{}
	for _, run := range r.runs {
		if run.TenantID == tenantID && run.ConnectorID == connectorID {
			result = append(result, cloneRun(run))
		}
	}
	slices.SortFunc(result, func(a, b directorydomain.IngestionRun) int {
		return cmp.Or(b.StartedAt.Compare(a.StartedAt), cmp.Compare(b.ID, a.ID))
	})
	return result[:min(limit, len(result))], nil
}

func (r *IngestionRunRepository) FindBatch(_ context.Context, tenantID, runID, batchID string) (*directorydomain.IngestionBatch, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, batch := range r.batches[runKey{tenantID, runID}] {
		if batch.BatchID == batchID {
			return new(cloneBatch(batch)), nil
		}
	}
	return nil, nil
}

func (r *IngestionRunRepository) RecordBatch(_ context.Context, batch directorydomain.IngestionBatch) (directorydomain.IngestionBatch, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := runKey{batch.TenantID, batch.RunID}
	for _, recorded := range r.batches[k] {
		if recorded.BatchID == batch.BatchID {
			return cloneBatch(recorded), nil
		}
	}
	batch = cloneBatch(batch)
	r.batches[k] = append(r.batches[k], batch)
	if run, ok := r.runs[k]; ok {
		run.Counts = run.Counts.Add(batch.Results)
		r.runs[k] = run
	}
	return cloneBatch(batch), nil
}

func (r *IngestionRunRepository) ListBatches(_ context.Context, tenantID, runID string) ([]directorydomain.IngestionBatch, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	batches := r.batches[runKey{tenantID, runID}]
	result := make([]directorydomain.IngestionBatch, len(batches))
	for n, batch := range batches {
		result[n] = cloneBatch(batch)
	}
	return result, nil
}

func (r *IngestionRunRepository) Complete(_ context.Context, tenantID, runID string, completedAt time.Time, disabled, deletedGroups int) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := runKey{tenantID, runID}
	run, ok := r.runs[k]
	if !ok || run.Status != directorydomain.RunRunning {
		return false, nil
	}
	run.Status, run.CompletedAt, run.Counts.Disabled, run.Counts.DeletedGroups = directorydomain.RunCompleted, &completedAt, disabled, deletedGroups
	r.runs[k] = run
	return true, nil
}

func cloneBatch(batch directorydomain.IngestionBatch) directorydomain.IngestionBatch {
	batch.Results = slices.Clone(batch.Results)
	return batch
}

func (r *IngestionRunRepository) WithConnectorLock(_ context.Context, tenantID, connectorID string, apply func() error) error {
	r.mu.Lock()
	if r.operationLocks == nil {
		r.operationLocks = map[key]*sync.Mutex{}
	}
	k := key{tenantID, connectorID}
	lock := r.operationLocks[k]
	if lock == nil {
		lock = &sync.Mutex{}
		r.operationLocks[k] = lock
	}
	r.mu.Unlock()
	if !lock.TryLock() {
		return directoryinternalports.ErrRunBusy
	}
	defer lock.Unlock()
	return apply()
}

func (r *IngestionRunRepository) SaveProgress(_ context.Context, run directorydomain.IngestionRun) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	k := runKey{run.TenantID, run.ID}
	stored := r.runs[k]
	stored.Status, stored.CompletedAt, stored.Counts.Disabled, stored.Counts.DeletedGroups, stored.Protection = run.Status, run.CompletedAt, run.Counts.Disabled, run.Counts.DeletedGroups, run.Protection
	r.runs[k] = cloneRun(stored)
	return nil
}

func cloneRun(run directorydomain.IngestionRun) directorydomain.IngestionRun {
	if run.Protection != nil {
		p := *run.Protection
		p.Candidates = slices.Clone(p.Candidates)
		p.GroupCandidates = slices.Clone(p.GroupCandidates)
		run.Protection = &p
	}
	return run
}
