package db_memory

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	workloaddomain "github.com/ambi/idmagic/idmagic/workloadidentity/domain"
	workloadports "github.com/ambi/idmagic/idmagic/workloadidentity/internal/ports"
)

type WAGRepository struct {
	settings  map[string]workloaddomain.WAGSettings
	providers map[string]workloaddomain.WAGProvider
	links     map[string]workloaddomain.WAGAgentLink
	replays   map[string]time.Time
	mu        sync.Mutex
}

func NewWAGRepository() *WAGRepository {
	return &WAGRepository{settings: make(map[string]workloaddomain.WAGSettings), providers: make(map[string]workloaddomain.WAGProvider), links: make(map[string]workloaddomain.WAGAgentLink), replays: make(map[string]time.Time)}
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
	current.Name, current.Enabled, current.JWKS = p.Name, p.Enabled, p.JWKS
	current.JWKSURI = p.JWKSURI
	current.Revision++
	provider, err := cloneWAGProvider(current)
	if err != nil {
		return false, err
	}
	r.providers[p.ID] = provider
	return true, nil
}

func (r *WAGRepository) ListLinks(_ context.Context, tenantID string, filter workloadports.WAGAgentLinkFilter) ([]workloaddomain.WAGAgentLink, error) {
	return r.selectLinks(func(l workloaddomain.WAGAgentLink) bool {
		return l.TenantID == tenantID && (filter.ProviderID == "" || l.ProviderID == filter.ProviderID) && (filter.AgentID == "" || l.AgentID == filter.AgentID)
	}), nil
}

func (r *WAGRepository) LinksForSubject(_ context.Context, tenantID, providerID, subject string) ([]workloaddomain.WAGAgentLink, error) {
	return r.selectLinks(func(l workloaddomain.WAGAgentLink) bool {
		return l.TenantID == tenantID && l.ProviderID == providerID && (l.Subject == "" || l.Subject == subject)
	}), nil
}

func (r *WAGRepository) selectLinks(match func(workloaddomain.WAGAgentLink) bool) []workloaddomain.WAGAgentLink {
	r.mu.Lock()
	defer r.mu.Unlock()
	links := make([]workloaddomain.WAGAgentLink, 0)
	for _, link := range r.links {
		if match(link) {
			links = append(links, cloneWAGAgentLink(link))
		}
	}
	slices.SortFunc(links, func(a, b workloaddomain.WAGAgentLink) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), strings.Compare(a.ID, b.ID))
	})
	return links
}

func (r *WAGRepository) CreateLink(_ context.Context, link workloaddomain.WAGAgentLink) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if provider, found := r.providers[link.ProviderID]; !found || provider.TenantID != link.TenantID {
		return false, nil
	}
	for _, existing := range r.links {
		if existing.ProviderID == link.ProviderID && existing.MatchKey() == link.MatchKey() {
			return true, workloaddomain.ErrWAGAgentLinkConflict
		}
	}
	r.links[link.ID] = cloneWAGAgentLink(link)
	r.advanceProvider(link.ProviderID)
	return true, nil
}

func (r *WAGRepository) UpdateLink(_ context.Context, tenantID, id string, update workloadports.WAGAgentLinkUpdate, at time.Time) (*workloaddomain.WAGAgentLink, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	link, found := r.links[id]
	if !found || link.TenantID != tenantID {
		return nil, nil
	}
	if update.AgentID != nil {
		link.AgentID = *update.AgentID
	}
	if update.Enabled != nil {
		link.Enabled = *update.Enabled
	}
	link.UpdatedAt = at
	r.links[id] = link
	r.advanceProvider(link.ProviderID)
	link = cloneWAGAgentLink(link)
	return &link, nil
}

func (r *WAGRepository) DeleteLink(_ context.Context, tenantID, id string) (*workloaddomain.WAGAgentLink, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	link, found := r.links[id]
	if !found || link.TenantID != tenantID {
		return nil, nil
	}
	delete(r.links, id)
	r.advanceProvider(link.ProviderID)
	return &link, nil
}

func (r *WAGRepository) advanceProvider(id string) {
	provider := r.providers[id]
	provider.Revision++
	r.providers[id] = provider
}

func cloneWAGAgentLink(link workloaddomain.WAGAgentLink) workloaddomain.WAGAgentLink {
	link.Claims = slices.Clone(link.Claims)
	return link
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
