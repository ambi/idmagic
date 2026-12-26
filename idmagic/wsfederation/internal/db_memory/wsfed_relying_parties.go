package db_memory

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"

	"github.com/ambi/idmagic/idmagic/shared/kernel"
	sharedmem "github.com/ambi/idmagic/idmagic/shared/storage/db_memory"

	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"
)

var _ wsfedports.WsFedRelyingPartyRepository = (*WsFedRelyingPartyRepository)(nil)

// WsFedRelyingPartyRepository は、通常の RP を wtrealm で、Entra の連携を Microsoft 365 の Application の
// ID で保持する。PostgreSQL の主キーと Entra のテナント ID の一意索引に合わせる。
type WsFedRelyingPartyRepository struct {
	mu    sync.RWMutex
	parts map[string]*wsfeddomain.WsFedRelyingParty
	entra map[string]*wsfeddomain.WsFedRelyingParty
}

func NewWsFedRelyingPartyRepository() *WsFedRelyingPartyRepository {
	return &WsFedRelyingPartyRepository{
		parts: map[string]*wsfeddomain.WsFedRelyingParty{},
		entra: map[string]*wsfeddomain.WsFedRelyingParty{},
	}
}

// Seed は、Entra の連携なら InsertEntra と同じく、そうでなければ Save と同じく保存する。
func (r *WsFedRelyingPartyRepository) Seed(rp *wsfeddomain.WsFedRelyingParty) {
	if rp.EntraProfile != nil {
		_ = r.InsertEntra(rp)
		return
	}
	_ = r.Save(context.Background(), rp)
}

func cloneRelyingParty(rp *wsfeddomain.WsFedRelyingParty) *wsfeddomain.WsFedRelyingParty {
	cloned := *rp
	cloned.ReplyURLs = slices.Clone(rp.ReplyURLs)
	cloned.ClaimPolicy.Rules = slices.Clone(rp.ClaimPolicy.Rules)
	if rp.UsernameTokenIdentifier != nil {
		cloned.UsernameTokenIdentifier = new(*rp.UsernameTokenIdentifier)
	}
	if rp.EntraProfile != nil {
		profile := *rp.EntraProfile
		profile.Domains = slices.Clone(rp.EntraProfile.Domains)
		cloned.EntraProfile = &profile
	}
	return &cloned
}

func entraKey(tenantID, applicationID string) string {
	return sharedmem.ScopedKey(tenantID, applicationID, kernel.DefaultTenantID)
}

func (r *WsFedRelyingPartyRepository) FindByWtrealm(_ context.Context, tenantID, wtrealm string) (*wsfeddomain.WsFedRelyingParty, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rp := r.parts[sharedmem.ScopedKey(tenantID, wtrealm, kernel.DefaultTenantID)]
	if rp == nil {
		return nil, nil
	}
	return cloneRelyingParty(rp), nil
}

func (r *WsFedRelyingPartyRepository) ListAll(_ context.Context, tenantID string) ([]*wsfeddomain.WsFedRelyingParty, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*wsfeddomain.WsFedRelyingParty, 0)
	for _, rp := range r.parts {
		if rp.TenantID == tenantID {
			out = append(out, cloneRelyingParty(rp))
		}
	}
	for _, rp := range r.entra {
		if rp.TenantID == tenantID {
			out = append(out, cloneRelyingParty(rp))
		}
	}
	slices.SortFunc(out, func(a, b *wsfeddomain.WsFedRelyingParty) int {
		if c := strings.Compare(a.Wtrealm, b.Wtrealm); c != 0 {
			return c
		}
		return strings.Compare(a.ApplicationID, b.ApplicationID)
	})
	return out, nil
}

func (r *WsFedRelyingPartyRepository) Save(_ context.Context, rp *wsfeddomain.WsFedRelyingParty) error {
	if rp.EntraProfile != nil {
		return errors.New("entra federation: save the Entra profile through UpdateEntra")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	sharedmem.DefaultScope(&rp.TenantID, kernel.DefaultTenantID)
	r.parts[sharedmem.ScopedKey(rp.TenantID, rp.Wtrealm, kernel.DefaultTenantID)] = cloneRelyingParty(rp)
	return nil
}

func (r *WsFedRelyingPartyRepository) Delete(_ context.Context, tenantID, wtrealm string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.parts, sharedmem.ScopedKey(tenantID, wtrealm, kernel.DefaultTenantID))
	return nil
}

// Update は排他ロックの間に最新の通常の RP を読み、change の結果を当てる。
func (r *WsFedRelyingPartyRepository) Update(_ context.Context, tenantID, wtrealm string, change wsfedports.RelyingPartyChange) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(tenantID, wtrealm, kernel.DefaultTenantID)
	var current *wsfeddomain.WsFedRelyingParty
	if stored := r.parts[key]; stored != nil {
		current = cloneRelyingParty(stored)
	}
	outcome, err := change(current)
	if err != nil {
		return err
	}
	switch outcome {
	case wsfedports.RelyingPartySaved:
		if current != nil {
			r.parts[key] = cloneRelyingParty(current)
		}
	case wsfedports.RelyingPartyDeleted:
		delete(r.parts, key)
	}
	return nil
}

func (r *WsFedRelyingPartyRepository) FindEntra(_ context.Context, tenantID, applicationID string) (*wsfeddomain.WsFedRelyingParty, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	rp := r.entra[entraKey(tenantID, applicationID)]
	if rp == nil {
		return nil, nil
	}
	return cloneRelyingParty(rp), nil
}

// UpdateEntra は排他ロックの間に、対象とほかのアプリの Entra の連携を読み、change の結果を当てる。
func (r *WsFedRelyingPartyRepository) UpdateEntra(_ context.Context, tenantID, applicationID string, change wsfedports.EntraChange) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	var current *wsfeddomain.WsFedRelyingParty
	others := make([]*wsfeddomain.WsFedRelyingParty, 0)
	for _, rp := range r.entra {
		switch {
		case rp.TenantID != tenantID:
		case rp.ApplicationID == applicationID:
			current = cloneRelyingParty(rp)
		default:
			others = append(others, cloneRelyingParty(rp))
		}
	}
	slices.SortFunc(others, func(a, b *wsfeddomain.WsFedRelyingParty) int {
		return strings.Compare(a.ApplicationID, b.ApplicationID)
	})
	outcome, err := change(current, others)
	if err != nil || outcome != wsfedports.RelyingPartySaved || current == nil {
		return err
	}
	r.entra[entraKey(tenantID, applicationID)] = cloneRelyingParty(current)
	return nil
}

// InsertEntra は Microsoft 365 の Application の Entra の連携を作る。同じテナントに同じ Entra のテナント
// ID の連携があれば ErrEntraTenantInUse を返す。
func (r *WsFedRelyingPartyRepository) InsertEntra(rp *wsfeddomain.WsFedRelyingParty) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, existing := range r.entra {
		if existing.TenantID == rp.TenantID && existing.EntraProfile.EntraTenantID == rp.EntraProfile.EntraTenantID {
			return wsfeddomain.ErrEntraTenantInUse
		}
	}
	r.entra[entraKey(rp.TenantID, rp.ApplicationID)] = cloneRelyingParty(rp)
	return nil
}

// DeleteEntra は、Application の削除に合わせて Entra の連携を消す。PostgreSQL の外部キーの連鎖に当たる。
// ドメインが残れば消さずに ErrEntraFederationDomainsRemain を返し、Application の削除を止める。
func (r *WsFedRelyingPartyRepository) DeleteEntra(_ context.Context, tenantID, applicationID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := entraKey(tenantID, applicationID)
	if rp := r.entra[key]; rp != nil && rp.EntraProfile != nil && len(rp.EntraProfile.Domains) > 0 {
		return wsfeddomain.ErrEntraFederationDomainsRemain
	}
	delete(r.entra, key)
	return nil
}
