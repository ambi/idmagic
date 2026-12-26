package db_postgres

import (
	"context"
	"errors"
	"math"
	"time"

	"github.com/jackc/pgx/v5"

	authdomain "github.com/ambi/idmagic/idmagic/authentication/domain"
	signinriskports "github.com/ambi/idmagic/idmagic/authentication/internal/signinrisk/ports"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
)

// Repository は、見慣れたサインインの性質とリスクのあるサインインの PostgreSQL 実装。
type Repository struct{ Pool sharedpg.DB }

func (r *Repository) queries() *Queries { return New(r.Pool) }

func (r *Repository) Familiarity(
	ctx context.Context, tenantID, userID string, hashes signinriskports.PropertyHashes, since time.Time,
) (signinriskports.Familiarity, error) {
	row, err := r.queries().FindFamiliarity(ctx, FindFamiliarityParams{
		TenantID: tenantID, UserID: userID, Since: since, DeviceHash: hashes.Device, NetworkHash: hashes.Network,
		CountryHash: hashes.Country, AsnHash: hashes.ASN,
	})
	if err != nil {
		return signinriskports.Familiarity{}, err
	}
	// 空のハッシュ (Cookie のない要求) は、値を持たない行と一致しても見慣れたものにしない。
	return signinriskports.Familiarity{
		HasHistory:      row.HasHistory,
		DeviceFamiliar:  hashes.Device != "" && row.DeviceFamiliar,
		NetworkFamiliar: hashes.Network != "" && row.NetworkFamiliar,

		HasCountryHistory: row.HasCountryHistory,
		CountryFamiliar:   hashes.Country != "" && row.CountryFamiliar,
		HasASNHistory:     row.HasAsnHistory,
		ASNFamiliar:       hashes.ASN != "" && row.AsnFamiliar,
	}, nil
}

// Remember は性質を一件ずつ upsert してから種類ごとに上限まで削る。途中で失敗すると一部だけが
// 記録されるが、記録の欠落は次のサインインで見慣れない側へ倒れるだけなので、トランザクションにしない。
func (r *Repository) Remember(
	ctx context.Context, tenantID, userID string, properties []signinriskports.FamiliarProperty, seenAt time.Time, limit int,
) error {
	return remember(ctx, r.queries(), tenantID, userID, properties, seenAt, limit)
}

func remember(
	ctx context.Context, q *Queries, tenantID, userID string,
	properties []signinriskports.FamiliarProperty, seenAt time.Time, limit int,
) error {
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

func (r *Repository) DeleteIdleBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	properties, err := r.queries().DeleteIdleFamiliarProperties(ctx, cutoff)
	if err != nil {
		return 0, err
	}
	locations, err := r.queries().DeleteIdleSignInLocations(ctx, cutoff)
	return properties + locations, err
}

func (r *Repository) LastLocation(
	ctx context.Context, tenantID, userID string, since time.Time,
) (*authdomain.SignInLocation, error) {
	row, err := r.queries().FindLastSignInLocation(ctx, FindLastSignInLocationParams{TenantID: tenantID, UserID: userID, Since: since})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &authdomain.SignInLocation{
		Latitude: row.Latitude, Longitude: row.Longitude, AccuracyRadiusKm: row.AccuracyRadiusKm,
		At: row.SignedInAt.UTC(),
	}, nil
}

func (r *Repository) RememberLocation(
	ctx context.Context, tenantID, userID string, location authdomain.SignInLocation,
) error {
	return r.queries().RememberSignInLocation(ctx, RememberSignInLocationParams{
		UserID: userID, TenantID: tenantID, Latitude: location.Latitude, Longitude: location.Longitude,
		AccuracyRadiusKm: location.AccuracyRadiusKm, SignedInAt: location.At,
	})
}
