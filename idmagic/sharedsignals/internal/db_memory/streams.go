package db_memory

import (
	"context"
	"slices"
	"sync"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/kernel"
	sharedmem "github.com/ambi/idmagic/idmagic/shared/storage/db_memory"

	ssdomain "github.com/ambi/idmagic/idmagic/sharedsignals/domain"
)

// SsfStreamRepository は SsfStream の in-memory 実装。
type SsfStreamRepository struct {
	mu      sync.RWMutex
	streams map[string]*ssdomain.SsfStream // key: sharedmem.TenantKey(tenant_id, id)
	// deliveries は状態の変更に伴って配送を捨てるか待ち時間をなくす先である。つながなければ配送を変えない。
	deliveries *SecurityEventDeliveryRepository
}

// NewLinkedRepositories は、状態の変更が配送に、配送の取り出しがストリームの状態に従う一組を返す。
// ロックは入れ子にしない。
func NewLinkedRepositories() (*SsfStreamRepository, *SecurityEventDeliveryRepository) {
	streams, deliveries := NewSsfStreamRepository(), NewSecurityEventDeliveryRepository()
	streams.deliveries, deliveries.streams = deliveries, streams
	return streams, deliveries
}

func NewSsfStreamRepository() *SsfStreamRepository {
	return &SsfStreamRepository{streams: map[string]*ssdomain.SsfStream{}}
}

func cloneStream(s *ssdomain.SsfStream) *ssdomain.SsfStream {
	cloned := *s
	cloned.EventTypes = slices.Clone(s.EventTypes)
	cloned.AuditEventTypes = slices.Clone(s.AuditEventTypes)
	cloned.EventsRequested = slices.Clone(s.EventsRequested)
	return &cloned
}

func (r *SsfStreamRepository) ListAll(_ context.Context, tenantID string) ([]*ssdomain.SsfStream, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]*ssdomain.SsfStream, 0)
	for _, s := range r.streams {
		if s.TenantID == tenantID {
			out = append(out, cloneStream(s))
		}
	}
	slices.SortFunc(out, func(a, b *ssdomain.SsfStream) int { return a.CreatedAt.Compare(b.CreatedAt) })
	return out, nil
}

func (r *SsfStreamRepository) FindByID(_ context.Context, tenantID, id string) (*ssdomain.SsfStream, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	s := r.streams[sharedmem.ScopedKey(tenantID, id, kernel.DefaultTenantID)]
	if s == nil {
		return nil, nil
	}
	return cloneStream(s), nil
}

func (r *SsfStreamRepository) Save(_ context.Context, s *ssdomain.SsfStream) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(s.TenantID, s.ID, kernel.DefaultTenantID)
	saved := cloneStream(s)
	saved.ConsecutiveFailures, saved.FirstFailureAt, saved.LastVerificationAt = 0, nil, nil
	if existing := r.streams[key]; existing != nil {
		saved.Status, saved.StatusChangedBy, saved.StatusReason = existing.Status, existing.StatusChangedBy, existing.StatusReason
		saved.ConsecutiveFailures, saved.FirstFailureAt = existing.ConsecutiveFailures, existing.FirstFailureAt
		saved.LastVerificationAt, saved.ClientID = existing.LastVerificationAt, existing.ClientID
	} else if s.ClientID != "" {
		for _, other := range r.streams {
			if other.TenantID == s.TenantID && other.ClientID == s.ClientID {
				return ssdomain.ErrClientStreamExists
			}
		}
	}
	r.streams[key] = saved
	return nil
}

func (r *SsfStreamRepository) Delete(_ context.Context, tenantID, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.streams, sharedmem.ScopedKey(tenantID, id, kernel.DefaultTenantID))
	return nil
}

func (r *SsfStreamRepository) DeleteUnlessHeld(_ context.Context, tenantID, id string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := sharedmem.ScopedKey(tenantID, id, kernel.DefaultTenantID)
	if s := r.streams[key]; s == nil || s.HeldByAdministrator() {
		return false, nil
	}
	delete(r.streams, key)
	return true, nil
}

func (r *SsfStreamRepository) ChangeStatus(_ context.Context, tenantID, id string, change ssdomain.StatusChange) (*ssdomain.StatusChangeResult, error) {
	result := r.changeStatus(tenantID, id, change)
	if result == nil || !result.Applied || r.deliveries == nil {
		return result, nil
	}
	switch {
	case change.Status == ssdomain.SsfStreamStatusDisabled:
		r.deliveries.discard(tenantID, id, func(d *ssdomain.SecurityEventDelivery) bool { return !d.SentWhileStopped() })
	case change.Status == ssdomain.SsfStreamStatusEnabled && result.Previous != ssdomain.SsfStreamStatusEnabled:
		r.deliveries.resume(tenantID, id)
	}
	return result, nil
}

func (r *SsfStreamRepository) changeStatus(tenantID, id string, change ssdomain.StatusChange) *ssdomain.StatusChangeResult {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.streams[sharedmem.ScopedKey(tenantID, id, kernel.DefaultTenantID)]
	if s == nil {
		return nil
	}
	result := &ssdomain.StatusChangeResult{Previous: s.Status}
	if change.Actor != ssdomain.SsfStreamStatusActorAdmin && s.HeldByAdministrator() {
		return result
	}
	at := change.At
	s.Status, s.StatusChangedBy, s.StatusReason, s.UpdatedAt = change.Status, change.Actor, change.Reason, &at
	if change.Status == ssdomain.SsfStreamStatusEnabled {
		s.ConsecutiveFailures, s.FirstFailureAt = 0, nil
	}
	result.Applied = true
	return result
}

func (r *SsfStreamRepository) ReserveVerification(_ context.Context, tenantID, id string, now time.Time, interval time.Duration) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.streams[sharedmem.ScopedKey(tenantID, id, kernel.DefaultTenantID)]
	if s == nil || (s.LastVerificationAt != nil && s.LastVerificationAt.After(now.Add(-interval))) {
		return false, nil
	}
	s.LastVerificationAt = &now
	return true, nil
}

// stopped は配送を止めているストリームの集合を返す。鍵は streamKey である。
func (r *SsfStreamRepository) stopped() map[string]bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := map[string]bool{}
	for _, s := range r.streams {
		if !s.IsEnabled() {
			out[streamKey(s.TenantID, s.ID)] = true
		}
	}
	return out
}

func streamKey(tenantID, streamID string) string { return tenantID + "/" + streamID }

// RecordDeliveryFailure は連続の失敗を数え、閾値で一時停止したときに true を返す。
func (r *SsfStreamRepository) RecordDeliveryFailure(_ context.Context, tenantID, id string, now time.Time) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.streams[sharedmem.ScopedKey(tenantID, id, kernel.DefaultTenantID)]
	if s == nil {
		return false, nil
	}
	s.ConsecutiveFailures++
	if s.FirstFailureAt == nil {
		first := now
		s.FirstFailureAt = &first
	}
	if !s.IsEnabled() || s.ConsecutiveFailures < ssdomain.AutoPauseFailures || now.Sub(*s.FirstFailureAt) < ssdomain.AutoPauseElapsed {
		return false, nil
	}
	s.Status, s.StatusChangedBy, s.StatusReason = ssdomain.SsfStreamStatusPaused, ssdomain.SsfStreamStatusActorSystem, ssdomain.AutoPauseReason
	s.UpdatedAt = &now
	return true, nil
}

// RecordDeliverySuccess は連続の失敗の記録を消す。
func (r *SsfStreamRepository) RecordDeliverySuccess(_ context.Context, tenantID, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s := r.streams[sharedmem.ScopedKey(tenantID, id, kernel.DefaultTenantID)]; s != nil {
		s.ConsecutiveFailures = 0
		s.FirstFailureAt = nil
	}
	return nil
}
