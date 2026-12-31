package usecases

import (
	"testing"
	"time"

	rows "github.com/ambi/idmagic/idmagic/shared/storage/testing_rows"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	dbpg "github.com/ambi/idmagic/idmagic/tenancy/internal/db_postgres"
)

//spec:covers REQ-TENANCY-004: 外装の参照を変えられなければ、登録では画像を残さず、削除では画像を消さず、やり直しで画像と参照がそろうこと。
func TestBrandingAssetChangesTogetherWithItsReference(t *testing.T) {
	db := rows.DB(t)
	brandingRepo := &dbpg.TenantBrandingRepository{Pool: db}
	assetStore := &dbpg.TenantBrandingAssetStore{Pool: db}
	const tenantID = tenancydomain.DefaultTenantID
	png := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	for _, kind := range []tenancydomain.TenantBrandingAssetKind{tenancydomain.TenantBrandingAssetKindLogo, tenancydomain.TenantBrandingAssetKindFavicon} {
		t.Run(string(kind), func(t *testing.T) {
			key := rows.ID("asset-" + string(kind))
			upload := func() error {
				_, err := UploadBrandingAsset(t.Context(), brandingRepo, tenantID, UploadBrandingAssetInput{
					Kind: kind, ObjectKey: key, Data: png, URL: "/tenant-branding-assets/" + key, Now: time.Now().UTC(),
				})
				return err
			}
			remove := func() error {
				_, err := DeleteBrandingAsset(t.Context(), brandingRepo, tenantID, kind, time.Now().UTC())
				return err
			}
			assertAsset := func(want bool) {
				t.Helper()
				asset, err := assetStore.Find(t.Context(), tenantID, kind, key)
				if err != nil {
					t.Fatal(err)
				}
				branding, err := GetBranding(t.Context(), brandingRepo, tenantID)
				if err != nil {
					t.Fatal(err)
				}
				reference := branding.LogoObjectKey
				if kind == tenancydomain.TenantBrandingAssetKindFavicon {
					reference = branding.FaviconObjectKey
				}
				if (asset != nil) != want || (reference == key) != want {
					t.Fatalf("画像=%v 参照=%q、そろって %v のはず", asset != nil, reference, want)
				}
			}
			refused := func(change func() error, want bool) {
				t.Helper()
				restore := rows.RefuseWrites(t, db, "INSERT OR UPDATE", "tenant_brandings")
				if err := change(); err == nil {
					t.Fatal("外装を保存できないのに成功した")
				}
				restore()
				assertAsset(want)
			}

			refused(upload, false)
			if err := upload(); err != nil {
				t.Fatalf("やり直した登録: %v", err)
			}
			assertAsset(true)
			refused(remove, true)
			if err := remove(); err != nil {
				t.Fatalf("やり直した削除: %v", err)
			}
			assertAsset(false)
		})
	}
}
