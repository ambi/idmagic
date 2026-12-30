package usecases

import (
	"context"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/ambi/idmagic/idmagic/shared/mediavalidation"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// MaxTenantBrandingAssetBytes は branding ロゴ / favicon の最大サイズ (
// の Application icon と同じ上限)。
const MaxTenantBrandingAssetBytes = 256 * 1024

var (
	ErrInvalidBranding          = errors.New("invalid tenant branding")
	ErrInvalidBrandingAssetKind = errors.New("branding asset kind must be logo or favicon")
	ErrBrandingAssetRequired    = errors.New("branding asset file is required")
	ErrBrandingAssetTooLarge    = errors.New("branding asset exceeds 256KiB")
	ErrBrandingAssetFormat      = errors.New("branding asset must be PNG, JPEG, WebP, or GIF")
)

// BrandingUpdateInput は branding のテキスト / 色 / リンクの部分更新を表す。nil の
// フィールドは現状維持。空文字列を含む非 nil 値はそのフィールドを更新し、空文字列は
// 未設定に戻すことを意味する (TenantBrandingUpdateRequest の SCL 記述通り)。
type BrandingUpdateInput struct {
	CheckCurrent func(*tenancydomain.TenantBranding) error
	ProductName  *string
	PrimaryColor *string
	AccentColor  *string
	FooterLink1  *tenancydomain.TenantFooterLink
	FooterLink2  *tenancydomain.TenantFooterLink
	FooterText   *string
	SignInAside  *tenancydomain.TenantSignInAside
}

// GetBranding は tenant の branding を返す。未設定なら tenant_id だけを持つ空の
// TenantBranding を返し、呼び出し側 (HTTP 層) が常に non-nil を扱えるようにする
// (TenantUserAttributeSchema と同型のパターン)。
func GetBranding(ctx context.Context, repo tenantports.TenantBrandingRepository, tenantID string) (*tenancydomain.TenantBranding, error) {
	branding, err := repo.FindByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	if branding == nil {
		return &tenancydomain.TenantBranding{TenantID: tenantID}, nil
	}
	return branding, nil
}

// UpdateBranding は branding のテキスト / 色 / リンクを部分更新する。色は hex 形式と
// コントラスト比、リンクは https scheme のみを検証し、満たさない値は拒否する。
func UpdateBranding(
	ctx context.Context, repo tenantports.TenantBrandingRepository,
	tenantID string, input BrandingUpdateInput, now time.Time,
) (*tenancydomain.TenantBranding, error) {
	return repo.Update(ctx, tenantID, func(existing *tenancydomain.TenantBranding) (*tenancydomain.TenantBranding, error) {
		return updateBranding(existing, tenantID, input, now)
	})
}

func updateBranding(existing *tenancydomain.TenantBranding, tenantID string, input BrandingUpdateInput, now time.Time) (*tenancydomain.TenantBranding, error) {
	branding := &tenancydomain.TenantBranding{TenantID: tenantID}
	if existing != nil {
		branding = &tenancydomain.TenantBranding{}
		*branding = *existing
	}
	branding.TenantID = tenantID
	if input.CheckCurrent != nil {
		if err := input.CheckCurrent(branding); err != nil {
			return nil, err
		}
	}
	if input.ProductName != nil {
		branding.ProductName = strings.TrimSpace(*input.ProductName)
	}
	if input.PrimaryColor != nil {
		branding.PrimaryColor = strings.TrimSpace(*input.PrimaryColor)
	}
	if input.AccentColor != nil {
		branding.AccentColor = strings.TrimSpace(*input.AccentColor)
	}
	if input.FooterLink1 != nil {
		branding.FooterLink1 = normalizeFooterLink(*input.FooterLink1)
	}
	if input.FooterLink2 != nil {
		branding.FooterLink2 = normalizeFooterLink(*input.FooterLink2)
	}
	if input.FooterText != nil {
		branding.FooterText = strings.TrimSpace(*input.FooterText)
	}
	if input.SignInAside != nil {
		if input.SignInAside.Mode == "" {
			return nil, ErrInvalidBranding
		}
		aside, err := input.SignInAside.Normalized()
		if err != nil {
			return nil, errors.Join(ErrInvalidBranding, err)
		}
		branding.SignInAside = aside
	}
	t := normalizeNow(now)
	branding.UpdatedAt = t
	if existing == nil || existing.CreatedAt.IsZero() {
		branding.CreatedAt = t
	}
	if err := branding.Validate(); err != nil {
		return nil, errors.Join(ErrInvalidBranding, err)
	}
	return branding, nil
}

func normalizeFooterLink(link tenancydomain.TenantFooterLink) tenancydomain.TenantFooterLink {
	return tenancydomain.TenantFooterLink{Label: strings.TrimSpace(link.Label), URL: strings.TrimSpace(link.URL)}
}

// DetectBrandingAssetContentType は idmagic/shared/mediavalidation の magic byte 判定に
// 委譲し、branding asset 固有のエラー値にマップする (Application icon と検証
// ロジックを共有する)。
func DetectBrandingAssetContentType(data []byte) (string, error) {
	contentType, err := mediavalidation.DetectImageContentType(data, MaxTenantBrandingAssetBytes)
	switch {
	case errors.Is(err, mediavalidation.ErrImageRequired):
		return "", ErrBrandingAssetRequired
	case errors.Is(err, mediavalidation.ErrImageTooLarge):
		return "", ErrBrandingAssetTooLarge
	case errors.Is(err, mediavalidation.ErrImageFormat):
		return "", ErrBrandingAssetFormat
	case err != nil:
		return "", err
	}
	return contentType, nil
}

// UploadBrandingAssetInput は branding ロゴ / favicon のアップロード入力。
type UploadBrandingAssetInput struct {
	Kind      tenancydomain.TenantBrandingAssetKind
	ObjectKey string
	Data      []byte
	URL       string
	Now       time.Time
}

// UploadBrandingAsset は branding ロゴ / favicon を検証・保存し、TenantBranding の
// 参照 (object_key / url) を更新する (と同型)。
func UploadBrandingAsset(
	ctx context.Context, brandingRepo tenantports.TenantBrandingRepository, assetStore tenantports.TenantBrandingAssetStore,
	tenantID string, in UploadBrandingAssetInput,
) (*tenancydomain.TenantBranding, error) {
	if !in.Kind.Valid() {
		return nil, ErrInvalidBrandingAssetKind
	}
	contentType, err := DetectBrandingAssetContentType(in.Data)
	if err != nil {
		return nil, err
	}
	now := normalizeNow(in.Now)
	objectKey := strings.TrimSpace(in.ObjectKey)
	if objectKey == "" {
		objectKey, err = spec.NewUUIDv4()
		if err != nil {
			return nil, err
		}
	}
	asset := &tenancydomain.TenantBrandingAsset{
		TenantID: tenantID, Kind: in.Kind, ID: objectKey,
		ContentType: contentType, SizeBytes: len(in.Data), Data: slices.Clone(in.Data),
		CreatedAt: now, UpdatedAt: now,
	}
	if err := assetStore.Create(ctx, asset); err != nil {
		return nil, err
	}

	return brandingRepo.Update(ctx, tenantID, func(existing *tenancydomain.TenantBranding) (*tenancydomain.TenantBranding, error) {
		branding := &tenancydomain.TenantBranding{TenantID: tenantID}
		if existing != nil {
			branding = &tenancydomain.TenantBranding{}
			*branding = *existing
		}
		branding.TenantID = tenantID
		switch in.Kind {
		case tenancydomain.TenantBrandingAssetKindLogo:
			branding.LogoObjectKey = objectKey
			branding.LogoURL = in.URL
		case tenancydomain.TenantBrandingAssetKindFavicon:
			branding.FaviconObjectKey = objectKey
			branding.FaviconURL = in.URL
		}
		if existing == nil || existing.CreatedAt.IsZero() {
			branding.CreatedAt = now
		}
		branding.UpdatedAt = now
		if err := branding.Validate(); err != nil {
			return nil, errors.Join(ErrInvalidBranding, err)
		}
		return branding, nil
	})
}

// DeleteBrandingAsset は branding の保存済みロゴまたは favicon を削除し、TenantBranding
// の参照を空に戻す。branding が未設定のテナントに対しては no-op (
// DeleteApplicationIcon と同じく冪等)。
func DeleteBrandingAsset(
	ctx context.Context, brandingRepo tenantports.TenantBrandingRepository, assetStore tenantports.TenantBrandingAssetStore,
	tenantID string, kind tenancydomain.TenantBrandingAssetKind, now time.Time,
) (*tenancydomain.TenantBranding, error) {
	if !kind.Valid() {
		return nil, ErrInvalidBrandingAssetKind
	}
	if err := assetStore.DeleteByTenant(ctx, tenantID, kind); err != nil {
		return nil, err
	}
	result, err := brandingRepo.Update(ctx, tenantID, func(existing *tenancydomain.TenantBranding) (*tenancydomain.TenantBranding, error) {
		if existing == nil {
			return nil, nil //nolint:nilnil // nil は未設定のままで保存しない結果である。
		}
		updated := *existing
		updated.TenantID = tenantID
		switch kind {
		case tenancydomain.TenantBrandingAssetKindLogo:
			updated.LogoObjectKey = ""
			updated.LogoURL = ""
		case tenancydomain.TenantBrandingAssetKindFavicon:
			updated.FaviconObjectKey = ""
			updated.FaviconURL = ""
		}
		updated.UpdatedAt = normalizeNow(now)
		return &updated, nil
	})
	if err == nil && result == nil {
		return &tenancydomain.TenantBranding{TenantID: tenantID}, nil
	}
	return result, err
}
