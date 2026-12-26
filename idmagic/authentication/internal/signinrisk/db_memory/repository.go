// Package db_memory は、見慣れたサインインの性質とリスクのあるサインインのメモリの実装である。
package db_memory

import (
	"cmp"
	"context"
	"slices"
	"sync"
	"time"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
)

type propertyKey struct {
	tenantID, userID string
	kind             signinriskports.PropertyKind
	valueHash        string
}

// Repository は、見慣れた性質を最後の利用の時刻とともに持ち、リスクのあるサインインを ID で持つ。
type Repository struct {
	mu       sync.Mutex
	lastSeen map[propertyKey]time.Time
	signIns  map[string]signinriskports.RiskySignIn
	// locations は User の ID ごとの直前の位置である。User の ID はテナントをまたいで一意である。
	locations map[string]tenantLocation
}

type tenantLocation struct {
	tenantID string
	location authdomain.SignInLocation
}

func NewRepository() *Repository {
	return &Repository{
		lastSeen: map[propertyKey]time.Time{}, signIns: map[string]signinriskports.RiskySignIn{},
		locations: map[string]tenantLocation{},
	}
}

func (r *Repository) Familiarity(
	_ context.Context, tenantID, userID string, hashes signinriskports.PropertyHashes, since time.Time,
) (signinriskports.Familiarity, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out signinriskports.Familiarity
	for key, seenAt := range r.lastSeen {
		if key.tenantID != tenantID || key.userID != userID || seenAt.Before(since) {
			continue
		}
		out.HasHistory = true
		out.HasCountryHistory = out.HasCountryHistory || key.kind == signinriskports.PropertyCountry
		out.HasASNHistory = out.HasASNHistory || key.kind == signinriskports.PropertyASN
		switch {
		case key.kind == signinriskports.PropertyDevice && hashes.Device != "" && key.valueHash == hashes.Device:
			out.DeviceFamiliar = true
		case key.kind == signinriskports.PropertyNetwork && hashes.Network != "" && key.valueHash == hashes.Network:
			out.NetworkFamiliar = true
		case key.kind == signinriskports.PropertyCountry && hashes.Country != "" && key.valueHash == hashes.Country:
			out.CountryFamiliar = true
		case key.kind == signinriskports.PropertyASN && hashes.ASN != "" && key.valueHash == hashes.ASN:
			out.ASNFamiliar = true
		}
	}
	return out, nil
}

func (r *Repository) Remember(
	_ context.Context, tenantID, userID string, properties []signinriskports.FamiliarProperty, seenAt time.Time, limit int,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.remember(tenantID, userID, properties, seenAt, limit)
	return nil
}

func (r *Repository) remember(
	tenantID, userID string, properties []signinriskports.FamiliarProperty, seenAt time.Time, limit int,
) {
	for _, property := range properties {
		key := propertyKey{tenantID: tenantID, userID: userID, kind: property.Kind, valueHash: property.ValueHash}
		if previous, ok := r.lastSeen[key]; !ok || previous.Before(seenAt) {
			r.lastSeen[key] = seenAt
		}
	}
	r.trim(tenantID, userID, limit)
}

// trim は種類ごとに最後の利用の新しい limit 件を残す。
func (r *Repository) trim(tenantID, userID string, limit int) {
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

func (r *Repository) DeleteIdleBefore(_ context.Context, cutoff time.Time) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var deleted int64
	for key, seenAt := range r.lastSeen {
		if seenAt.Before(cutoff) {
			delete(r.lastSeen, key)
			deleted++
		}
	}
	for userID, stored := range r.locations {
		if stored.location.At.Before(cutoff) {
			delete(r.locations, userID)
			deleted++
		}
	}
	return deleted, nil
}

func (r *Repository) LastLocation(
	_ context.Context, tenantID, userID string, since time.Time,
) (*authdomain.SignInLocation, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	stored, ok := r.locations[userID]
	if !ok || stored.tenantID != tenantID || stored.location.At.Before(since) {
		return nil, nil
	}
	return &stored.location, nil
}

func (r *Repository) RememberLocation(
	_ context.Context, tenantID, userID string, location authdomain.SignInLocation,
) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if stored, ok := r.locations[userID]; !ok || !location.At.Before(stored.location.At) {
		r.locations[userID] = tenantLocation{tenantID: tenantID, location: location}
	}
	return nil
}
