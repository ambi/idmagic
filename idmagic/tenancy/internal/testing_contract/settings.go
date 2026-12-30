package testing_contract

import (
	"context"
	"errors"
	"testing"
	"time"

	notificationports "github.com/ambi/idmagic/idmagic/shared/notification/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
)

// SettingsFixture の TenantA と TenantB は存在するテナントである。NewID はアセットの ID に使う UUID を返す。
type SettingsFixture struct {
	Templates tenantports.NotificationTemplateRepository
	Branding  tenantports.TenantBrandingRepository
	Assets    tenantports.TenantBrandingAssetStore
	TenantA   string
	TenantB   string
	Now       time.Time
	NewID     func() string
}

// RunSettings は、テナントが上書きする通知テンプレートとブランド設定の保存先の約束を検査する。
func RunSettings(t *testing.T, newFixture func(*testing.T) SettingsFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, SettingsFixture)
	}{
		{"通知テンプレートの往復", templateRoundTrip},
		{"通知テンプレートのテナント", templateTenant},
		{"ブランド設定", branding},
		{"ブランドアセット", brandingAssets},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

func findTemplate(t *testing.T, f SettingsFixture, tenantID, locale string) *notificationports.TemplateOverride {
	t.Helper()
	got, err := f.Templates.FindByKey(context.Background(), tenantID, notificationports.TemplateKeyPasswordReset, locale)
	if err != nil {
		t.Fatalf("FindByKey: %v", err)
	}
	return got
}

// templateRoundTrip は、通知テンプレートの上書きを (種類, ロケール) ごとに読み戻し、再保存が作成の時刻を保ち、削除が
// 既定へ戻すことを確かめる。通知の送信は、上書きがあればその文面を使い、なければ組み込みの文面を使う。
//
//spec:covers REQ-TENANCY-016, REQ-TENANCY-039: 通知テンプレートの上書きの件名、本文、差出人の表示名を (種類, ロケール) ごとに読み戻し、再保存は作成の時刻を保ち、削除は上書きのあったことを返して既定へ戻すこと。
func templateRoundTrip(t *testing.T, f SettingsFixture) {
	t.Helper()
	ctx := context.Background()
	if got := findTemplate(t, f, f.TenantA, "ja"); got != nil {
		t.Fatalf("保存の前の FindByKey = %+v", got)
	}
	override := &notificationports.TemplateOverride{
		TenantID: f.TenantA, Key: notificationports.TemplateKeyPasswordReset, Locale: "ja",
		Subject: "パスワード再設定", BodyText: "{{reset_url}}", BodyHTML: "<p>{{reset_url}}</p>", FromDisplayName: "サポート",
		CreatedAt: f.Now, UpdatedAt: f.Now.Add(time.Second),
	}
	testing_roundtrip.RequireFullyPopulated(t, *override)
	if err := putTemplate(ctx, f, override); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got := findTemplate(t, f, f.TenantA, "ja")
	if got == nil {
		t.Fatal("保存した上書きを読めない")
	}
	testing_roundtrip.AssertEqual(t, *override, *got)
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Templates.Update(ctx, f.TenantA, override.Key, "ja", func(current *notificationports.TemplateOverride) (*notificationports.TemplateOverride, error) {
			during()
			return current, nil
		})
		return err
	})
	if other := findTemplate(t, f, f.TenantA, "en"); other != nil {
		t.Fatalf("ほかのロケールに上書きが現れた: %+v", other)
	}
	resaved := *override
	resaved.Subject, resaved.CreatedAt, resaved.UpdatedAt = "パスワード再設定（改訂）", f.Now.Add(time.Hour), f.Now.Add(time.Hour)
	if err := putTemplate(ctx, f, &resaved); err != nil {
		t.Fatalf("Save again: %v", err)
	}
	if got := findTemplate(t, f, f.TenantA, "ja"); got == nil || got.Subject != resaved.Subject || !got.CreatedAt.Equal(f.Now) {
		t.Fatalf("再保存した上書き = %+v、作成の時刻 %v を保つはず", got, f.Now)
	}
	if listed, err := f.Templates.ListAll(ctx, f.TenantA); err != nil || len(listed) != 1 || listed[0].Locale != "ja" {
		t.Fatalf("ListAll = (%+v, %v)", listed, err)
	}
	if deleted, err := f.Templates.Delete(ctx, f.TenantA, override.Key, "ja"); err != nil || !deleted {
		t.Fatalf("Delete = (%v, %v)、true のはず", deleted, err)
	}
	if deleted, err := f.Templates.Delete(ctx, f.TenantA, override.Key, "ja"); err != nil || deleted {
		t.Fatalf("二度目の Delete = (%v, %v)、false のはず", deleted, err)
	}
	if got := findTemplate(t, f, f.TenantA, "ja"); got != nil {
		t.Fatalf("削除した上書きが残る: %+v", got)
	}
}

// templateTenant は、別のテナントの上書きが見えず、更新が失敗すれば何も変えないことを確かめる。
//
//spec:covers REQ-TENANCY-016: 通知テンプレートの上書きは別のテナントから見えず、更新が失敗すれば何も変えないこと。
func templateTenant(t *testing.T, f SettingsFixture) {
	t.Helper()
	ctx := context.Background()
	override := &notificationports.TemplateOverride{
		TenantID: f.TenantA, Key: notificationports.TemplateKeyPasswordReset, Locale: "en",
		Subject: "Reset", BodyText: "text", BodyHTML: "<p>text</p>", CreatedAt: f.Now, UpdatedAt: f.Now,
	}
	if err := putTemplate(ctx, f, override); err != nil {
		t.Fatalf("Save: %v", err)
	}
	if got := findTemplate(t, f, f.TenantB, "en"); got != nil {
		t.Fatalf("別のテナントの FindByKey = %+v", got)
	}
	if listed, err := f.Templates.ListAll(ctx, f.TenantB); err != nil || len(listed) != 0 {
		t.Fatalf("別のテナントの ListAll = (%+v, %v)", listed, err)
	}
	if deleted, err := f.Templates.Delete(ctx, f.TenantB, override.Key, "en"); err != nil || deleted {
		t.Fatalf("別のテナントの Delete = (%v, %v)", deleted, err)
	}
	if _, err := f.Templates.Update(ctx, f.TenantA, override.Key, "en", func(current *notificationports.TemplateOverride) (*notificationports.TemplateOverride, error) {
		current.Subject = "discarded"
		return nil, errNoChange
	}); !errors.Is(err, errNoChange) {
		t.Fatalf("失敗する Update: %v", err)
	}
	if got := findTemplate(t, f, f.TenantA, "en"); got == nil || got.Subject != "Reset" {
		t.Fatalf("失敗した Update の後の上書き = %+v", got)
	}
}

// branding は、ブランド設定のすべての項目を読み戻し、別のテナントから引けず、更新が失敗すれば何も変えないことを確かめる。
// ログイン画面は読み出した設定で表示を組み立てる。
//
//spec:covers REQ-TENANCY-004: ブランド設定の製品名、ロゴ、ファビコン、配色、フッターのリンクと文言をすべて読み戻し、別のテナントからは見つからず、更新が失敗すれば何も変えないこと。
func branding(t *testing.T, f SettingsFixture) {
	t.Helper()
	ctx := context.Background()
	if got, err := f.Branding.FindByTenant(ctx, f.TenantA); err != nil || got != nil {
		t.Fatalf("保存の前の FindByTenant = (%+v, %v)", got, err)
	}
	full := &tenancydomain.TenantBranding{
		TenantID: f.TenantA, ProductName: "Acme", LogoObjectKey: "logo/1", LogoURL: "https://cdn.example/logo.png",
		FaviconObjectKey: "favicon/1", FaviconURL: "https://cdn.example/favicon.png", PrimaryColor: "#112233", AccentColor: "#445566",
		FooterLink1: tenancydomain.TenantFooterLink{Label: "Terms", URL: "https://acme.example/terms"},
		FooterLink2: tenancydomain.TenantFooterLink{Label: "Privacy", URL: "https://acme.example/privacy"},
		FooterText:  "© Acme",
		SignInAside: tenancydomain.TenantSignInAside{Mode: "custom", Title: "Welcome to Acme", Text: "Sign in with your work account."},
		CreatedAt:   f.Now, UpdatedAt: f.Now.Add(time.Second),
	}
	testing_roundtrip.RequireFullyPopulated(t, *full)
	if err := putBranding(ctx, f, full); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := f.Branding.FindByTenant(ctx, f.TenantA)
	if err != nil || got == nil {
		t.Fatalf("FindByTenant = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *full, *got)
	testing_invariants.RequireRejected(t, *full,
		func(b *tenancydomain.TenantBranding) error {
			_, err := f.Branding.Update(ctx, f.TenantA, func(*tenancydomain.TenantBranding) (*tenancydomain.TenantBranding, error) { return b, nil })
			return err
		},
		func() (*tenancydomain.TenantBranding, error) { return f.Branding.FindByTenant(ctx, f.TenantA) })
	if leaked, err := f.Branding.FindByTenant(ctx, f.TenantB); err != nil || leaked != nil {
		t.Fatalf("別のテナントの FindByTenant = (%+v, %v)", leaked, err)
	}
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Branding.Update(ctx, f.TenantA, func(current *tenancydomain.TenantBranding) (*tenancydomain.TenantBranding, error) {
			during()
			return current, nil
		})
		return err
	})
	if _, err := f.Branding.Update(ctx, f.TenantA, func(current *tenancydomain.TenantBranding) (*tenancydomain.TenantBranding, error) {
		current.ProductName = "discarded"
		return nil, errNoChange
	}); !errors.Is(err, errNoChange) {
		t.Fatalf("失敗する Update: %v", err)
	}
	if got, err := f.Branding.FindByTenant(ctx, f.TenantA); err != nil || got == nil || got.ProductName != "Acme" {
		t.Fatalf("失敗した Update の後の設定 = (%+v, %v)", got, err)
	}
}

// brandingAssets は、ブランドアセットの内容を読み戻し、別のテナントから引けず、種類ごとに消せることを確かめる。
//
//spec:covers REQ-TENANCY-004, EX-TENANCY-004-02, REQ-TENANCY-035: ブランドアセットの種類、形式、大きさ、内容を読み戻し、別のテナントからは見つからず、種類ごとの削除はほかの種類を残すこと。
func brandingAssets(t *testing.T, f SettingsFixture) {
	t.Helper()
	ctx := context.Background()
	logo := &tenancydomain.TenantBrandingAsset{
		TenantID: f.TenantA, Kind: tenancydomain.TenantBrandingAssetKindLogo, ID: f.NewID(), ContentType: "image/png", SizeBytes: 3,
		Data: []byte{1, 2, 3}, CreatedAt: f.Now, UpdatedAt: f.Now.Add(time.Second),
	}
	favicon := &tenancydomain.TenantBrandingAsset{
		TenantID: f.TenantA, Kind: tenancydomain.TenantBrandingAssetKindFavicon, ID: f.NewID(), ContentType: "image/gif", SizeBytes: 1,
		Data: []byte{9}, CreatedAt: f.Now, UpdatedAt: f.Now,
	}
	testing_roundtrip.RequireFullyPopulated(t, *logo)
	for _, asset := range []*tenancydomain.TenantBrandingAsset{logo, favicon} {
		if err := f.Assets.Create(ctx, asset); err != nil {
			t.Fatalf("Save: %v", err)
		}
	}
	got, err := f.Assets.Find(ctx, f.TenantA, logo.Kind, logo.ID)
	if err != nil || got == nil {
		t.Fatalf("Find = (%+v, %v)", got, err)
	}
	testing_roundtrip.AssertEqual(t, *logo, *got)
	other := *logo
	other.Data, other.SizeBytes = []byte{4, 5}, 2
	testing_invariants.RequireCreateKeepsExisting(t, &other,
		func(a *tenancydomain.TenantBrandingAsset) error { return f.Assets.Create(ctx, a) },
		func() (*tenancydomain.TenantBrandingAsset, error) {
			return f.Assets.Find(ctx, f.TenantA, logo.Kind, logo.ID)
		})
	if leaked, err := f.Assets.Find(ctx, f.TenantB, logo.Kind, logo.ID); err != nil || leaked != nil {
		t.Fatalf("別のテナントの Find = (%+v, %v)", leaked, err)
	}
	if wrong, err := f.Assets.Find(ctx, f.TenantA, tenancydomain.TenantBrandingAssetKindFavicon, logo.ID); err != nil || wrong != nil {
		t.Fatalf("ほかの種類の Find = (%+v, %v)", wrong, err)
	}
	if err := f.Assets.DeleteByTenant(ctx, f.TenantA, logo.Kind); err != nil {
		t.Fatalf("DeleteByTenant: %v", err)
	}
	if gone, err := f.Assets.Find(ctx, f.TenantA, logo.Kind, logo.ID); err != nil || gone != nil {
		t.Fatalf("削除したアセット = (%+v, %v)", gone, err)
	}
	if kept, err := f.Assets.Find(ctx, f.TenantA, favicon.Kind, favicon.ID); err != nil || kept == nil {
		t.Fatalf("ほかの種類のアセット = (%+v, %v)、残るはず", kept, err)
	}
}

func putTemplate(ctx context.Context, f SettingsFixture, override *notificationports.TemplateOverride) error {
	_, err := f.Templates.Update(ctx, override.TenantID, override.Key, override.Locale, func(*notificationports.TemplateOverride) (*notificationports.TemplateOverride, error) {
		return override, nil
	})
	return err
}

func putBranding(ctx context.Context, f SettingsFixture, branding *tenancydomain.TenantBranding) error {
	_, err := f.Branding.Update(ctx, branding.TenantID, func(*tenancydomain.TenantBranding) (*tenancydomain.TenantBranding, error) { return branding, nil })
	return err
}
