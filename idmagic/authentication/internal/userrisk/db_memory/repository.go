// Package db_memory は、利用者のリスクのメモリの実装である。
package db_memory

import (
	"context"
	"slices"
	"sync"

	userriskports "github.com/ambi/idmagic/idmagic/authentication/internal/userrisk/ports"
)

// Repository は利用者のリスクを User の ID で持つ。
type Repository struct {
	mu    sync.Mutex
	risks map[string]userriskports.UserRisk
}

func NewRepository() *Repository {
	return &Repository{risks: map[string]userriskports.UserRisk{}}
}

func (r *Repository) find(tenantID, userID string) *userriskports.UserRisk {
	risk, ok := r.risks[userID]
	if !ok || risk.TenantID != tenantID {
		return nil
	}
	risk.Reasons = slices.Clone(risk.Reasons)
	return &risk
}

func (r *Repository) Find(_ context.Context, tenantID, userID string) (*userriskports.UserRisk, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.find(tenantID, userID), nil
}

func (r *Repository) Raise(_ context.Context, risk userriskports.UserRisk) (*userriskports.UserRisk, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	reasons := slices.Clone(risk.Reasons)
	if current := r.find(risk.TenantID, risk.UserID); current != nil {
		reasons = append(reasons, current.Reasons...)
		if current.Level.AtLeast(risk.Level) {
			risk.Level = current.Level
		}
		slices.Sort(reasons)
		reasons = slices.Compact(reasons)
		if risk.Level == current.Level && slices.Equal(reasons, current.Reasons) {
			return nil, nil
		}
	}
	slices.Sort(reasons)
	risk.Reasons = slices.Compact(reasons)
	r.risks[risk.UserID] = risk
	return r.find(risk.TenantID, risk.UserID), nil
}

func (r *Repository) Clear(_ context.Context, tenantID, userID string) (*userriskports.UserRisk, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cleared := r.find(tenantID, userID)
	if cleared != nil {
		delete(r.risks, userID)
	}
	return cleared, nil
}

func (r *Repository) DeleteAllForSub(_ context.Context, userID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.risks, userID)
	return nil
}
