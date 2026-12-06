package db_postgres

import (
	"context"
	"math"
	"time"

	signinriskports "github.com/ambi/idmagic/backend/authentication/internal/signinrisk/ports"
	sharedpg "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
)

// FamiliarPropertyRepository は見慣れたサインインの性質の PostgreSQL 実装 (wi-150)。
type FamiliarPropertyRepository struct{ Pool sharedpg.DB }

func (r *FamiliarPropertyRepository) queries() *Queries { return New(r.Pool) }

func (r *FamiliarPropertyRepository) Familiarity(
	ctx context.Context, tenantID, userID, deviceHash, networkHash string, since time.Time,
) (signinriskports.Familiarity, error) {
	row, err := r.queries().FindFamiliarity(ctx, FindFamiliarityParams{
		TenantID: tenantID, UserID: userID, Since: since, DeviceHash: deviceHash, NetworkHash: networkHash,
	})
	if err != nil {
		return signinriskports.Familiarity{}, err
	}
	// 空のハッシュ (Cookie のない要求) は、値を持たない行と一致しても見慣れたものにしない。
	return signinriskports.Familiarity{
		HasHistory:      row.HasHistory,
		DeviceFamiliar:  deviceHash != "" && row.DeviceFamiliar,
		NetworkFamiliar: networkHash != "" && row.NetworkFamiliar,
	}, nil
}

// Remember は性質を一件ずつ upsert してから種類ごとに上限まで削る。途中で失敗すると一部だけが
// 記録されるが、記録の欠落は次のサインインで見慣れない側へ倒れるだけなので、トランザクションにしない。
func (r *FamiliarPropertyRepository) Remember(
	ctx context.Context, tenantID, userID string, properties []signinriskports.FamiliarProperty, seenAt time.Time, limit int,
) error {
	q := r.queries()
	kinds := map[signinriskports.PropertyKind]struct{}{}
	for _, property := range properties {
		if err := q.RememberFamiliarProperty(ctx, RememberFamiliarPropertyParams{
			TenantID: tenantID, UserID: userID, Kind: string(property.Kind), ValueHash: property.ValueHash, SeenAt: seenAt,
		}); err != nil {
			return err
		}
		kinds[property.Kind] = struct{}{}
	}
	keep := int32(min(limit, math.MaxInt32)) //nolint:gosec // G115: bounded by MaxInt32 above.
	for kind := range kinds {
		if err := q.TrimFamiliarProperties(ctx, TrimFamiliarPropertiesParams{
			TenantID: tenantID, UserID: userID, Kind: string(kind), Keep: keep,
		}); err != nil {
			return err
		}
	}
	return nil
}

func (r *FamiliarPropertyRepository) DeleteIdleBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	return r.queries().DeleteIdleFamiliarProperties(ctx, cutoff)
}
