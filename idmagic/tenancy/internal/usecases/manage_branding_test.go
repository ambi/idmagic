package usecases

// 主要ユースケース追跡: REQ-TENANCY-004。

import (
	"context"
	"errors"
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	dbpg "github.com/ambi/idmagic/idmagic/tenancy/internal/db_postgres"
)

func TestGetBrandingReturnsEmptyForUnconfiguredTenant(t *testing.T) {
	repo := &dbpg.TenantBrandingRepository{Pool: rows.DB(t)}
	branding, err := GetBranding(context.Background(), repo, tenancydomain.DefaultTenantID)
	if err != nil {
		t.Fatal(err)
	}
	if branding == nil || branding.TenantID != tenancydomain.DefaultTenantID || branding.IsConfigured() {
		t.Fatalf("expected empty unconfigured branding, got %#v", branding)
	}
}

func TestUpdateBrandingPersistsAndClearsFields(t *testing.T) {
	repo := &dbpg.TenantBrandingRepository{Pool: rows.DB(t)}
	ctx := context.Background()
	now := time.Now().UTC()

	saved, err := UpdateBranding(ctx, repo, tenancydomain.DefaultTenantID, BrandingUpdateInput{
		ProductName:  new("Acme"),
		PrimaryColor: new("#0f172a"),
		FooterLink1:  &tenancydomain.TenantFooterLink{Label: "ヘルプ", URL: "https://support.example.com"},
		FooterText:   new("(c) Acme"),
	}, now)
	if err != nil {
		t.Fatalf("update failed: %v", err)
	}
	if saved.ProductName != "Acme" || saved.PrimaryColor != "#0f172a" || saved.FooterLink1.URL != "https://support.example.com" || saved.FooterLink1.Label != "ヘルプ" {
		t.Fatalf("unexpected saved branding: %#v", saved)
	}
	if !saved.IsConfigured() {
		t.Fatal("expected configured branding")
	}

	cleared, err := UpdateBranding(ctx, repo, tenancydomain.DefaultTenantID, BrandingUpdateInput{
		ProductName: new(""),
	}, now)
	if err != nil {
		t.Fatalf("clear failed: %v", err)
	}
	if cleared.ProductName != "" {
		t.Fatalf("expected product_name cleared, got %q", cleared.ProductName)
	}
	if cleared.PrimaryColor != "#0f172a" {
		t.Fatalf("expected untouched fields to survive partial update, got %#v", cleared)
	}
}

func TestUpdateBrandingRejectsNonHTTPSLinks(t *testing.T) {
	repo := &dbpg.TenantBrandingRepository{Pool: rows.DB(t)}
	cases := []string{"javascript:alert(1)", "http://example.com", "data:text/html,<script>1</script>"}
	for _, link := range cases {
		if _, err := UpdateBranding(context.Background(), repo, tenancydomain.DefaultTenantID, BrandingUpdateInput{
			FooterLink1: &tenancydomain.TenantFooterLink{Label: "ヘルプ", URL: link},
		}, time.Now().UTC()); !errors.Is(err, ErrInvalidBranding) {
			t.Fatalf("link %q: expected ErrInvalidBranding, got %v", link, err)
		}
	}
}

func TestUpdateBrandingRejectsIncompleteFooterLinks(t *testing.T) {
	repo := &dbpg.TenantBrandingRepository{Pool: rows.DB(t)}
	for _, link := range []tenancydomain.TenantFooterLink{{Label: "ヘルプ"}, {URL: "https://help.example.com"}} {
		if _, err := UpdateBranding(context.Background(), repo, tenancydomain.DefaultTenantID, BrandingUpdateInput{FooterLink1: &link}, time.Now().UTC()); !errors.Is(err, ErrInvalidBranding) {
			t.Fatalf("link %#v: expected ErrInvalidBranding, got %v", link, err)
		}
	}
}

func TestUpdateBrandingPersistsLowContrastColor(t *testing.T) {
	repo := &dbpg.TenantBrandingRepository{Pool: rows.DB(t)}
	branding, err := UpdateBranding(context.Background(), repo, tenancydomain.DefaultTenantID, BrandingUpdateInput{
		PrimaryColor: new("#eeeeee"),
	}, time.Now().UTC())
	if err != nil {
		t.Fatalf("expected low-contrast color to be saved, got %v", err)
	}
	if branding.PrimaryColor != "#eeeeee" {
		t.Fatalf("primary_color=%q, want #eeeeee", branding.PrimaryColor)
	}
}

func TestUploadAndDeleteBrandingAssetRoundTrip(t *testing.T) {
	brandingRepo := &dbpg.TenantBrandingRepository{Pool: rows.DB(t)}
	assetStore := &dbpg.TenantBrandingAssetStore{Pool: rows.DB(t)}
	ctx := context.Background()
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}

	branding, err := UploadBrandingAsset(ctx, brandingRepo, assetStore, tenancydomain.DefaultTenantID, UploadBrandingAssetInput{
		Kind: tenancydomain.TenantBrandingAssetKindLogo, Data: png, URL: "/tenant-branding-assets/logo/abc", Now: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("upload failed: %v", err)
	}
	if branding.LogoObjectKey == "" || branding.LogoURL != "/tenant-branding-assets/logo/abc" {
		t.Fatalf("unexpected branding after upload: %#v", branding)
	}

	stored, err := assetStore.Find(ctx, tenancydomain.DefaultTenantID, tenancydomain.TenantBrandingAssetKindLogo, branding.LogoObjectKey)
	if err != nil || stored == nil || stored.ContentType != "image/png" {
		t.Fatalf("expected stored png asset, got %#v err=%v", stored, err)
	}

	deleted, err := DeleteBrandingAsset(ctx, brandingRepo, assetStore, tenancydomain.DefaultTenantID, tenancydomain.TenantBrandingAssetKindLogo, time.Now().UTC())
	if err != nil {
		t.Fatalf("delete failed: %v", err)
	}
	if deleted.LogoObjectKey != "" || deleted.LogoURL != "" {
		t.Fatalf("expected logo reference cleared, got %#v", deleted)
	}
	if stillStored, _ := assetStore.Find(ctx, tenancydomain.DefaultTenantID, tenancydomain.TenantBrandingAssetKindLogo, branding.LogoObjectKey); stillStored != nil {
		t.Fatal("expected asset blob deleted")
	}
}

func TestUploadBrandingAssetRejectsSVG(t *testing.T) {
	brandingRepo := &dbpg.TenantBrandingRepository{Pool: rows.DB(t)}
	assetStore := &dbpg.TenantBrandingAssetStore{Pool: rows.DB(t)}
	_, err := UploadBrandingAsset(context.Background(), brandingRepo, assetStore, tenancydomain.DefaultTenantID, UploadBrandingAssetInput{
		Kind: tenancydomain.TenantBrandingAssetKindLogo, Data: []byte("<svg onload=alert(1)></svg>"), Now: time.Now().UTC(),
	})
	if !errors.Is(err, ErrBrandingAssetFormat) {
		t.Fatalf("expected ErrBrandingAssetFormat, got %v", err)
	}
}

func TestUploadBrandingAssetRejectsInvalidKind(t *testing.T) {
	brandingRepo := &dbpg.TenantBrandingRepository{Pool: rows.DB(t)}
	assetStore := &dbpg.TenantBrandingAssetStore{Pool: rows.DB(t)}
	_, err := UploadBrandingAsset(context.Background(), brandingRepo, assetStore, tenancydomain.DefaultTenantID, UploadBrandingAssetInput{
		Kind: "logo-mark", Data: []byte{0x89, 'P', 'N', 'G'}, Now: time.Now().UTC(),
	})
	if !errors.Is(err, ErrInvalidBrandingAssetKind) {
		t.Fatalf("expected ErrInvalidBrandingAssetKind, got %v", err)
	}
}

func TestDeleteBrandingAssetIsIdempotentForUnconfiguredTenant(t *testing.T) {
	brandingRepo := &dbpg.TenantBrandingRepository{Pool: rows.DB(t)}
	assetStore := &dbpg.TenantBrandingAssetStore{Pool: rows.DB(t)}
	branding, err := DeleteBrandingAsset(context.Background(), brandingRepo, assetStore, tenancydomain.DefaultTenantID, tenancydomain.TenantBrandingAssetKindFavicon, time.Now().UTC())
	if err != nil {
		t.Fatalf("expected no-op delete to succeed, got %v", err)
	}
	if branding.IsConfigured() {
		t.Fatalf("expected unconfigured branding, got %#v", branding)
	}
}
