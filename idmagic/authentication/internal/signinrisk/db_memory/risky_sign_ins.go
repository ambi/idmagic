package db_memory

import (
	"cmp"
	"context"
	"slices"
	"time"

	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
)

func (r *Repository) Record(_ context.Context, signIn signinriskports.RiskySignIn) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.signIns[signIn.ID] = clone(signIn)
	return nil
}

func clone(signIn signinriskports.RiskySignIn) signinriskports.RiskySignIn {
	signIn.RiskSignals = slices.Clone(signIn.RiskSignals)
	if signIn.ReviewedAt != nil {
		at := *signIn.ReviewedAt
		signIn.ReviewedAt = &at
	}
	return signIn
}

func (r *Repository) Find(_ context.Context, tenantID, id string) (*signinriskports.RiskySignIn, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.find(tenantID, id), nil
}

func (r *Repository) find(tenantID, id string) *signinriskports.RiskySignIn {
	signIn, ok := r.signIns[id]
	if !ok || signIn.TenantID != tenantID {
		return nil
	}
	signIn = clone(signIn)
	return &signIn
}

// compareNewestFirst は一覧の順序 (時刻と ID の降順) で a と b を比べる。
func compareNewestFirst(a, b signinriskports.RiskySignInPosition) int {
	return cmp.Or(b.DetectedAt.Compare(a.DetectedAt), cmp.Compare(b.ID, a.ID))
}

func position(signIn signinriskports.RiskySignIn) signinriskports.RiskySignInPosition {
	return signinriskports.RiskySignInPosition{DetectedAt: signIn.DetectedAt, ID: signIn.ID}
}

// matching は範囲に入る記録を新しい順に返す。
func (r *Repository) matching(
	filter signinriskports.RiskySignInFilter, keep func(signinriskports.RiskySignInPosition) bool,
) []signinriskports.RiskySignIn {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []signinriskports.RiskySignIn{}
	for _, signIn := range r.signIns {
		if signIn.TenantID == filter.TenantID && (filter.State == "" || signIn.State == filter.State) && keep(position(signIn)) {
			out = append(out, clone(signIn))
		}
	}
	slices.SortFunc(out, func(a, b signinriskports.RiskySignIn) int { return compareNewestFirst(position(a), position(b)) })
	return out
}

func (r *Repository) ListPage(
	_ context.Context, filter signinriskports.RiskySignInFilter, after *signinriskports.RiskySignInPosition, limit int,
) ([]signinriskports.RiskySignIn, error) {
	rows := r.matching(filter, func(p signinriskports.RiskySignInPosition) bool {
		return after == nil || compareNewestFirst(*after, p) < 0
	})
	return rows[:min(limit, len(rows))], nil
}

func (r *Repository) ListPageBefore(
	_ context.Context, filter signinriskports.RiskySignInFilter, before *signinriskports.RiskySignInPosition, limit int,
) ([]signinriskports.RiskySignIn, error) {
	rows := r.matching(filter, func(p signinriskports.RiskySignInPosition) bool {
		return before == nil || compareNewestFirst(p, *before) < 0
	})
	return rows[max(0, len(rows)-limit):], nil
}

func (r *Repository) Count(_ context.Context, filter signinriskports.RiskySignInFilter) (int64, error) {
	return int64(len(r.matching(filter, func(signinriskports.RiskySignInPosition) bool { return true }))), nil
}

func (r *Repository) Review(
	_ context.Context, review signinriskports.Review,
) (*signinriskports.RiskySignIn, bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	signIn := r.find(review.TenantID, review.ID)
	if signIn == nil || signIn.State == review.State {
		return signIn, false, nil
	}
	at := review.At
	signIn.State, signIn.ReviewedByUserID, signIn.ReviewedAt = review.State, review.ReviewerID, &at
	r.signIns[signIn.ID] = clone(*signIn)
	switch review.State {
	case signinriskports.ConfirmedSafe:
		r.remember(signIn.TenantID, signIn.UserID, signIn.Hashes.Properties(), review.At, review.PropertyLimit)
	case signinriskports.ConfirmedCompromised:
		for _, property := range signIn.Hashes.Properties() {
			delete(r.lastSeen, propertyKey{
				tenantID: signIn.TenantID, userID: signIn.UserID, kind: property.Kind, valueHash: property.ValueHash,
			})
		}
		delete(r.locations, signIn.UserID)
	case signinriskports.Unreviewed:
	}
	return signIn, true, nil
}

func (r *Repository) DeleteAllForSub(_ context.Context, userID string) error {
	r.deleteWhere(func(signIn signinriskports.RiskySignIn) bool { return signIn.UserID == userID })
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.locations, userID)
	return nil
}

func (r *Repository) DeleteDetectedBefore(_ context.Context, cutoff time.Time) (int64, error) {
	return r.deleteWhere(func(signIn signinriskports.RiskySignIn) bool { return signIn.DetectedAt.Before(cutoff) }), nil
}

func (r *Repository) deleteWhere(match func(signinriskports.RiskySignIn) bool) int64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	var deleted int64
	for id, signIn := range r.signIns {
		if match(signIn) {
			delete(r.signIns, id)
			deleted++
		}
	}
	return deleted
}
