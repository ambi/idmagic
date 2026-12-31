package db_postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// TenantBrandingRepository は branding config を PostgreSQL に保存する
// 。tenant_brandings は個別 nullable 列を持つ専用テーブルで、tenants には
// 列を追加しない。クエリは sqlc 生成。
type TenantBrandingRepository struct{ Pool sharedpg.DB }

func (r *TenantBrandingRepository) FindByTenant(ctx context.Context, tenantID string) (*tenancydomain.TenantBranding, error) {
	row, err := New(r.Pool).FindTenantBrandingByTenant(ctx, tenantID)
	return brandingFromRow(row, err)
}

func brandingFromRow(row *TenantBranding, err error) (*tenancydomain.TenantBranding, error) {
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	branding := &tenancydomain.TenantBranding{
		TenantID:         row.TenantID,
		ProductName:      row.ProductName.String,
		LogoObjectKey:    row.LogoObjectKey.String,
		LogoURL:          row.LogoUrl.String,
		FaviconObjectKey: row.FaviconObjectKey.String,
		FaviconURL:       row.FaviconUrl.String,
		PrimaryColor:     row.PrimaryColor.String,
		AccentColor:      row.AccentColor.String,
		FooterLink1:      tenancydomain.TenantFooterLink{Label: row.FooterLink1Label.String, URL: row.FooterLink1Url.String},
		FooterLink2:      tenancydomain.TenantFooterLink{Label: row.FooterLink2Label.String, URL: row.FooterLink2Url.String},
		FooterText:       row.FooterText.String,
		SignInAside: tenancydomain.TenantSignInAside{
			Mode: row.SignInAsideMode.String, Title: row.SignInAsideTitle.String, Text: row.SignInAsideText.String,
		},
		CreatedAt: row.CreatedAt,
		UpdatedAt: row.UpdatedAt,
	}
	return branding, branding.Validate()
}

func (r *TenantBrandingRepository) Update(ctx context.Context, tenantID string, change tenantports.BrandingChange) (*tenancydomain.TenantBranding, error) {
	return r.updateWith(ctx, tenantID, change, func(sharedpg.DB) error { return nil })
}

func (r *TenantBrandingRepository) UpdateAsset(ctx context.Context, tenantID string, kind tenancydomain.TenantBrandingAssetKind, asset *tenancydomain.TenantBrandingAsset, change tenantports.BrandingChange) (*tenancydomain.TenantBranding, error) {
	return r.updateWith(ctx, tenantID, change, func(db sharedpg.DB) error {
		assets := &TenantBrandingAssetStore{Pool: db}
		if asset == nil {
			return assets.DeleteByTenant(ctx, tenantID, kind)
		}
		return assets.Create(ctx, asset)
	})
}

// updateWith は、テナントの行を固定してから related を書き、change を当てた外装と一緒に確定する。
// change が nil を返せば外装は保存せず、related だけを確定する。
func (r *TenantBrandingRepository) updateWith(ctx context.Context, tenantID string, change tenantports.BrandingChange, related func(sharedpg.DB) error) (*tenancydomain.TenantBranding, error) {
	return sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (*tenancydomain.TenantBranding, error) {
		q := New(tx)
		if _, err := q.LockTenantForUpdate(ctx, tenantID); err != nil {
			return nil, err
		}
		if err := related(sharedpg.BindTransaction(tx)); err != nil {
			return nil, err
		}
		current, err := brandingFromRow(q.FindTenantBrandingByTenant(ctx, tenantID))
		if err != nil {
			return nil, err
		}
		updated, err := change(current)
		if err != nil || updated == nil {
			return nil, err
		}
		if err := saveBranding(ctx, q, updated); err != nil {
			return nil, err
		}
		return brandingFromRow(q.FindTenantBrandingByTenant(ctx, tenantID))
	})
}

func saveBranding(ctx context.Context, q *Queries, branding *tenancydomain.TenantBranding) error {
	if err := branding.Validate(); err != nil {
		return err
	}
	return q.SaveTenantBranding(ctx, SaveTenantBrandingParams{
		TenantID:         branding.TenantID,
		ProductName:      textOrNil(branding.ProductName),
		LogoObjectKey:    textOrNil(branding.LogoObjectKey),
		LogoUrl:          textOrNil(branding.LogoURL),
		FaviconObjectKey: textOrNil(branding.FaviconObjectKey),
		FaviconUrl:       textOrNil(branding.FaviconURL),
		PrimaryColor:     textOrNil(branding.PrimaryColor),
		AccentColor:      textOrNil(branding.AccentColor),
		FooterLink1Label: textOrNil(branding.FooterLink1.Label),
		FooterLink1Url:   textOrNil(branding.FooterLink1.URL),
		FooterLink2Label: textOrNil(branding.FooterLink2.Label),
		FooterLink2Url:   textOrNil(branding.FooterLink2.URL),
		FooterText:       textOrNil(branding.FooterText),
		SignInAsideMode:  textOrNil(branding.SignInAside.Mode),
		SignInAsideTitle: textOrNil(branding.SignInAside.Title),
		SignInAsideText:  textOrNil(branding.SignInAside.Text),
		CreatedAt:        branding.CreatedAt,
		UpdatedAt:        branding.UpdatedAt,
	})
}

func textOrNil(s string) pgtype.Text {
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

// TenantBrandingAssetStore は branding ロゴ / favicon blob を PostgreSQL に保存する。
// application_icons と同型だが専用テーブルに分離する。
type TenantBrandingAssetStore struct{ Pool sharedpg.DB }

func (s *TenantBrandingAssetStore) Create(ctx context.Context, asset *tenancydomain.TenantBrandingAsset) error {
	return New(s.Pool).CreateTenantBrandingAsset(ctx, CreateTenantBrandingAssetParams{
		TenantID: asset.TenantID, Kind: string(asset.Kind), ID: asset.ID,
		ContentType: asset.ContentType, SizeBytes: int32(asset.SizeBytes), //nolint:gosec // G115: asset size is bounded by upload limits, well under int32 max
		Data: asset.Data, CreatedAt: asset.CreatedAt, UpdatedAt: asset.UpdatedAt,
	})
}

func (s *TenantBrandingAssetStore) Find(ctx context.Context, tenantID string, kind tenancydomain.TenantBrandingAssetKind, id string) (*tenancydomain.TenantBrandingAsset, error) {
	row, err := New(s.Pool).GetTenantBrandingAsset(ctx, GetTenantBrandingAssetParams{
		TenantID: tenantID, Kind: string(kind), ID: id,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &tenancydomain.TenantBrandingAsset{
		TenantID: row.TenantID, Kind: tenancydomain.TenantBrandingAssetKind(row.Kind), ID: row.ID,
		ContentType: row.ContentType, SizeBytes: int(row.SizeBytes), Data: row.Data,
		CreatedAt: row.CreatedAt, UpdatedAt: row.UpdatedAt,
	}, nil
}

func (s *TenantBrandingAssetStore) DeleteByTenant(ctx context.Context, tenantID string, kind tenancydomain.TenantBrandingAssetKind) error {
	return New(s.Pool).DeleteTenantBrandingAssetsByKind(ctx, DeleteTenantBrandingAssetsByKindParams{
		TenantID: tenantID, Kind: string(kind),
	})
}
