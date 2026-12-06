// Package db_memory は見慣れたサインインの性質のメモリの実装である。
package db_memory

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	signinriskports "github.com/ambi/idmagic/backend/authentication/internal/signinrisk/ports"
)

type propertyKey struct {
	tenantID, userID string
	kind             signinriskports.PropertyKind
	valueHash        string
}

// FamiliarPropertyRepository は見慣れた性質を最後の利用の時刻とともに持つ。
type FamiliarPropertyRepository struct {
	mu       sync.Mutex
	lastSeen map[propertyKey]time.Time
}

func NewFamiliarPropertyRepository() *FamiliarPropertyRepository {
	return &FamiliarPropertyRepository{lastSeen: map[propertyKey]time.Time{}}
}

func (r *FamiliarPropertyRepository) Familiarity(
	_ context.Context, tenantID, userID, deviceHash, networkHash string, since time.Time,
) (signinriskports.Familiarity, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out signinriskports.Familiarity
	for key, seenAt := range r.lastSeen {
		if key.tenantID != tenantID || key.userID != userID || seenAt.Before(since) {
			continue
		}
		out.HasHistory = true
		switch {
		case key.kind == signinriskports.PropertyDevice && deviceHash != "" && key.valueHash == deviceHash:
			out.DeviceFamiliar = true
		case key.kind == signinriskports.PropertyNetwork && networkHash != "" && key.valueHash == networkHash:
			out.NetworkFamiliar = true
		}
	}
	return out, nil
}

func (r *FamiliarPropertyRepository) Remember(
	_ context.Context, tenantID, userID string, properties []signinriskports.FamiliarProperty, seenAt time.Time, limit int,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, property := range properties {
		key := propertyKey{tenantID: tenantID, userID: userID, kind: property.Kind, valueHash: property.ValueHash}
		if previous, ok := r.lastSeen[key]; !ok || previous.Before(seenAt) {
			r.lastSeen[key] = seenAt
		}
	}
	r.trim(tenantID, userID, limit)
	return nil
}

// trim は種類ごとに最後の利用の新しい limit 件を残す。
func (r *FamiliarPropertyRepository) trim(tenantID, userID string, limit int) {
	byKind := map[signinriskports.PropertyKind][]propertyKey{}
	for key := range r.lastSeen {
		if key.tenantID == tenantID && key.userID == userID {
			byKind[key.kind] = append(byKind[key.kind], key)
		}
	}
	for _, keys := range byKind {
		slices.SortFunc(keys, func(a, b propertyKey) int {
			return cmp.Or(r.lastSeen[b].Compare(r.lastSeen[a]), cmp.Compare(a.valueHash, b.valueHash))
		})
		for _, key := range keys[min(limit, len(keys)):] {
			delete(r.lastSeen, key)
		}
	}
}

func (r *FamiliarPropertyRepository) DeleteIdleBefore(_ context.Context, cutoff time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var deleted int64
	for key, seenAt := range r.lastSeen {
		if seenAt.Before(cutoff) {
			delete(r.lastSeen, key)
			deleted++
		}
	}
	return deleted, nil
}
