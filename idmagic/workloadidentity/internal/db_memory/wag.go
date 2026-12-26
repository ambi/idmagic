package db_memory

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
)

type WAGRepository struct {
	settings  map[string]workloaddomain.WAGSettings
	providers map[string]workloaddomain.WAGProvider
	replays   map[string]time.Time
	mu        sync.Mutex
}

func NewWAGRepository() *WAGRepository {
	return &WAGRepository{settings: make(map[string]workloaddomain.WAGSettings), providers: make(map[string]workloaddomain.WAGProvider), replays: make(map[string]time.Time)}
}

func (r *WAGRepository) Settings(_ context.Context, tenantID string) (workloaddomain.WAGSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.settings[tenantID], nil
}

func (r *WAGRepository) SetEnabled(_ context.Context, tenantID string, enabled bool) (workloaddomain.WAGSettings, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	settings := r.settings[tenantID]
	if settings.Enabled != enabled {
		settings.Enabled = enabled
		settings.Revision++
		r.settings[tenantID] = settings
	}
	return settings, nil
}

func (r *WAGRepository) List(_ context.Context, tenantID string) ([]workloaddomain.WAGProvider, error) {
	return r.list(tenantID, "")
}

func (r *WAGRepository) FindByIssuer(_ context.Context, tenantID, issuer string) ([]workloaddomain.WAGProvider, error) {
	return r.list(tenantID, issuer)
}

func (r *WAGRepository) list(tenantID, issuer string) ([]workloaddomain.WAGProvider, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	providers := make([]workloaddomain.WAGProvider, 0)
	for _, p := range r.providers {
		if p.TenantID != tenantID || (issuer != "" && p.Issuer != issuer) {
			continue
		}
		provider, err := cloneWAGProvider(p)
		if err != nil {
			return nil, err
		}
		providers = append(providers, provider)
	}
	slices.SortFunc(providers, func(a, b workloaddomain.WAGProvider) int { return strings.Compare(a.ID, b.ID) })
	return providers, nil
}

func (r *WAGRepository) Find(_ context.Context, tenantID, id string) (*workloaddomain.WAGProvider, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	p, found := r.providers[id]
	if !found || p.TenantID != tenantID {
		return nil, nil
	}
	provider, err := cloneWAGProvider(p)
	return &provider, err
}

func (r *WAGRepository) Create(_ context.Context, p workloaddomain.WAGProvider) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.providers {
		if existing.TenantID == p.TenantID && p.OverlapsIssuer(existing) {
			return workloaddomain.ErrWAGProviderOverlap
		}
	}
	provider, err := cloneWAGProvider(p)
	if err != nil {
		return err
	}
	r.providers[p.ID] = provider
	return nil
}

func (r *WAGRepository) Update(_ context.Context, p workloaddomain.WAGProvider) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	current, found := r.providers[p.ID]
	if !found || current.TenantID != p.TenantID || current.Revision != p.Revision {
		return false, nil
	}
	current.Name, current.Enabled, current.Policies, current.JWKS = p.Name, p.Enabled, p.Policies, p.JWKS
	current.JWKSURI = p.JWKSURI
	current.Revision++
	provider, err := cloneWAGProvider(current)
	if err != nil {
		return false, err
	}
	r.providers[p.ID] = provider
	return true, nil
}

func (r *WAGRepository) CommitRedemption(_ context.Context, g workloaddomain.VerifiedWAG, now time.Time) (workloaddomain.WAGCommitResult, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	settings := r.settings[g.TenantID]
	p, found := r.providers[g.ProviderID]
	if !found || p.TenantID != g.TenantID || !p.Enabled || p.Revision != g.ProviderRevision || !settings.Enabled || settings.Revision != g.SettingsRevision {
		return workloaddomain.WAGTrustChanged, nil
	}
	for key, expiresAt := range r.replays {
		if !now.Before(expiresAt) {
			delete(r.replays, key)
		}
	}
	key := g.ReplayKey()
	if _, seen := r.replays[key]; seen {
		return workloaddomain.WAGReplayed, nil
	}
	r.replays[key] = g.ExpiresAt
	return workloaddomain.WAGCommitted, nil
}

func cloneWAGProvider(p workloaddomain.WAGProvider) (workloaddomain.WAGProvider, error) {
	encoded, err := json.Marshal(p)
	if err != nil {
		return workloaddomain.WAGProvider{}, err
	}
	var provider workloaddomain.WAGProvider
	err = json.Unmarshal(encoded, &provider)
	return provider, err
}
