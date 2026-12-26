package db_memory

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/kernel"

	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	oauthports "github.com/ambi/idmagic/idmagic/oauth2/ports"
	sharedmem "github.com/ambi/idmagic/idmagic/shared/storage/db_memory"
)

// OAuth2ClientRepository (OAuth2)
type OAuth2ClientRepository struct {
	mu          sync.RWMutex
	clients     map[string]*oauthdomain.OAuth2Client
	credentials map[string][]oauthdomain.ClientSecretCredential
}

func NewClientRepository() *OAuth2ClientRepository {
	return &OAuth2ClientRepository{clients: map[string]*oauthdomain.OAuth2Client{}, credentials: map[string][]oauthdomain.ClientSecretCredential{}}
}

func cloneClient(client *oauthdomain.OAuth2Client) *oauthdomain.OAuth2Client {
	if client == nil {
		return nil
	}
	cloned := *client
	cloned.RedirectURIs = slices.Clone(client.RedirectURIs)
	cloned.PostLogoutRedirectURIs = slices.Clone(client.PostLogoutRedirectURIs)
	cloned.McpEntitlementResourceIDs = slices.Clone(client.McpEntitlementResourceIDs)
	cloned.GrantTypes = slices.Clone(client.GrantTypes)
	cloned.ResponseTypes = slices.Clone(client.ResponseTypes)
	cloned.JWKS = maps.Clone(client.JWKS)
	return &cloned
}

func (r *OAuth2ClientRepository) Update(_ context.Context, tenantID, clientID string, change func(*oauthdomain.OAuth2Client) (*oauthdomain.OAuth2Client, error)) (*oauthdomain.OAuth2Client, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(tenantID, clientID, kernel.DefaultTenantID)
	updated, err := change(cloneClient(r.clients[key]))
	if err != nil {
		return nil, err
	}
	if updated == nil {
		delete(r.clients, key)
		delete(r.credentials, clientID)
		return nil, nil
	}
	r.clients[key] = cloneClient(updated)
	return cloneClient(updated), nil
}

func (r *OAuth2ClientRepository) Seed(c *oauthdomain.OAuth2Client) {
	_ = r.Save(context.Background(), c)
}

func (r *OAuth2ClientRepository) FindByID(_ context.Context, tenantID, clientID string) (*oauthdomain.OAuth2Client, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return cloneClient(r.clients[sharedmem.ScopedKey(tenantID, clientID, kernel.DefaultTenantID)]), nil
}

func (r *OAuth2ClientRepository) LookupBindableClient(ctx context.Context, tenantID, clientID string) (bool, bool, error) {
	client, err := r.FindByID(ctx, tenantID, clientID)
	if err != nil || client == nil {
		return false, false, err
	}
	return true, client.AgentClientAuthMethodAllowed(), nil
}

func (r *OAuth2ClientRepository) Save(_ context.Context, c *oauthdomain.OAuth2Client) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	sharedmem.DefaultScope(&c.TenantID, kernel.DefaultTenantID)
	r.clients[sharedmem.ScopedKey(c.TenantID, c.ClientID, kernel.DefaultTenantID)] = cloneClient(c)
	return nil
}

func (r *OAuth2ClientRepository) InsertClientMetadataDocument(_ context.Context, c *oauthdomain.OAuth2Client) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(c.TenantID, c.ClientID, kernel.DefaultTenantID)
	if _, exists := r.clients[key]; exists {
		return clientports.ErrClientAlreadyRegistered
	}
	r.clients[key] = cloneClient(c)
	return nil
}

func (r *OAuth2ClientRepository) Delete(_ context.Context, tenantID, clientID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.clients, sharedmem.ScopedKey(tenantID, clientID, kernel.DefaultTenantID))
	delete(r.credentials, clientID)
	return nil
}

func (r *OAuth2ClientRepository) FindAll(_ context.Context, tenantID string) ([]*oauthdomain.OAuth2Client, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*oauthdomain.OAuth2Client, 0, len(r.clients))
	for _, c := range r.clients {
		if c.TenantID == tenantID {
			out = append(out, cloneClient(c))
		}
	}
	return out, nil
}

// ListPage implements ports.OAuth2ClientRepository.ListPage
// : keyset pagination ordered by ClientID ascending — matching the
// admin handler's pre-existing re-sort of FindAll's rows — strictly after
// afterClientID ("" for the first page).
func (r *OAuth2ClientRepository) ListPage(_ context.Context, tenantID, afterClientID string, limit int) ([]*oauthdomain.OAuth2Client, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*oauthdomain.OAuth2Client, 0, len(r.clients))
	for _, c := range r.clients {
		if c.TenantID == tenantID {
			out = append(out, cloneClient(c))
		}
	}
	key := func(c *oauthdomain.OAuth2Client) (string, string) { return c.ClientID, c.ClientID }
	return sharedmem.KeysetPage(out, key, false, afterClientID, afterClientID, limit), nil
}

func (r *OAuth2ClientRepository) ListPageBefore(_ context.Context, tenantID, beforeClientID string, limit int) ([]*oauthdomain.OAuth2Client, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*oauthdomain.OAuth2Client, 0, len(r.clients))
	for _, c := range r.clients {
		if c.TenantID == tenantID {
			out = append(out, cloneClient(c))
		}
	}
	key := func(c *oauthdomain.OAuth2Client) (string, string) { return c.ClientID, c.ClientID }
	return sharedmem.KeysetPageBefore(out, key, false, beforeClientID, beforeClientID, limit), nil
}

func (r *OAuth2ClientRepository) ListClientSecretCredentials(_ context.Context, clientID string) ([]oauthdomain.ClientSecretCredential, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return append([]oauthdomain.ClientSecretCredential(nil), r.credentials[clientID]...), nil
}

func (r *OAuth2ClientRepository) SaveClientSecretCredential(_ context.Context, credential oauthdomain.ClientSecretCredential) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.credentials[credential.ClientID] = append(r.credentials[credential.ClientID], credential)
	return nil
}

func (r *OAuth2ClientRepository) IssueClientSecretCredential(_ context.Context, legacy *oauthdomain.ClientSecretCredential, credential oauthdomain.ClientSecretCredential, maxActive int, now time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	credentials := r.credentials[credential.ClientID]
	if len(credentials) == 0 && legacy != nil {
		credentials = append(credentials, *legacy)
	}
	active := 0
	for _, existing := range credentials {
		if existing.IsActiveAt(now) {
			active++
		}
	}
	if active >= maxActive {
		return oauthports.ErrClientSecretCredentialLimitExceeded
	}
	r.credentials[credential.ClientID] = append(credentials, credential)
	return nil
}

func (r *OAuth2ClientRepository) UpdateClientSecretCredential(_ context.Context, credential oauthdomain.ClientSecretCredential) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for i := range r.credentials[credential.ClientID] {
		if r.credentials[credential.ClientID][i].ID == credential.ID {
			r.credentials[credential.ClientID][i] = credential
			return nil
		}
	}
	return nil
}
