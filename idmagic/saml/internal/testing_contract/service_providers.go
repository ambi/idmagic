package testing_contract

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	samlports "github.com/ambi/idmagic/idmagic/saml/ports"
	"github.com/ambi/idmagic/idmagic/shared/testing_invariants"
	"github.com/ambi/idmagic/idmagic/shared/testing_roundtrip"
)

// ServiceProviderFixture の TenantA と TenantB は、呼び出しごとに新しい、SP のないテナントである。
type ServiceProviderFixture struct {
	Providers samlports.SamlServiceProviderRepository
	TenantA   string
	TenantB   string
	Now       time.Time
}

// RunServiceProviders は、SAML の SP の登録の保存先の約束を検査する。
func RunServiceProviders(t *testing.T, newFixture func(*testing.T) ServiceProviderFixture) {
	t.Helper()
	for _, p := range []struct {
		name  string
		check func(*testing.T, ServiceProviderFixture)
	}{
		{"SP の往復", serviceProviderRoundTrip},
		{"SP の更新", serviceProviderUpdate},
		{"SP の一覧とテナント", serviceProviderListAndTenant},
		{"SP の削除", serviceProviderDelete},
	} {
		t.Run(p.name, func(t *testing.T) { p.check(t, newFixture(t)) })
	}
}

// applicationOwned は SP の保存が書かないアプリケーションとの関連を往復から外す。関連はアプリケーションの登録が書く。
var applicationOwned = testing_roundtrip.Except("ApplicationID", "アプリケーションとの関連はアプリケーションの登録が書く")

func newServiceProvider(f ServiceProviderFixture, tenantID, entityID string) *samldomain.SamlServiceProvider {
	return &samldomain.SamlServiceProvider{
		TenantID: tenantID, IDPProfileID: samldomain.DefaultIDPProfileID, EntityID: entityID,
		ACSURLs: []string{"https://sp.example.com/acs"},
		ClaimPolicy: claimdomain.ClaimMappingPolicy{
			NameID: claimdomain.NameIdConfiguration{Format: samldomain.SamlNameIDFormatPersistent, SourceAttribute: "user_id"},
		},
		CreatedAt: f.Now, UpdatedAt: f.Now,
	}
}

func saveServiceProvider(t *testing.T, f ServiceProviderFixture, sp *samldomain.SamlServiceProvider) {
	t.Helper()
	if err := f.Providers.Create(context.Background(), sp); err != nil {
		t.Fatalf("Create: %v", err)
	}
}

// replaceServiceProvider は、保存済みの SP の内容を sp に置き換える。
func replaceServiceProvider(f ServiceProviderFixture, entityID string, sp *samldomain.SamlServiceProvider) error {
	updated, err := f.Providers.Update(context.Background(), f.TenantA, entityID, func(current *samldomain.SamlServiceProvider) error {
		*current = *sp
		return nil
	})
	if err == nil && updated == nil {
		return errors.New("contract: the service provider does not exist")
	}
	return err
}

func findServiceProvider(t *testing.T, f ServiceProviderFixture, tenantID, entityID string) *samldomain.SamlServiceProvider {
	t.Helper()
	got, err := f.Providers.FindByEntityID(context.Background(), tenantID, entityID)
	if err != nil {
		t.Fatalf("FindByEntityID: %v", err)
	}
	return got
}

// serviceProviderRoundTrip は、SP のすべての項目を entityID と一覧から読み戻すことを確かめる。SSO は読み出した ACS、
// audience、NameID と属性の規則、署名の要否で応答を組み立て、AuthnRequest を検証する。
//
//spec:covers REQ-SAML-002, REQ-SAML-006, REQ-SAML-007, REQ-SAML-009: SP の IdP プロファイル、表示名、ACS、SLO、audience、NameID と属性の規則、署名の要否、AuthnRequest の署名の証明書、時刻をすべて entityID と一覧から読み戻すこと。
func serviceProviderRoundTrip(t *testing.T, f ServiceProviderFixture) {
	t.Helper()
	if got := findServiceProvider(t, f, f.TenantA, "urn:sp:full"); got != nil {
		t.Fatalf("保存の前の FindByEntityID = %+v", got)
	}
	full := newServiceProvider(f, f.TenantA, "urn:sp:full")
	full.DisplayName, full.SLOURL, full.Audience = "Full SP", "https://sp.example.com/slo", "urn:sp:audience"
	full.ACSURLs = []string{"https://sp.example.com/acs", "https://sp.example.com/acs2"}
	full.ClaimPolicy.Rules = []claimdomain.ClaimMappingRule{{
		ClaimType: "email", Source: claimdomain.ClaimSourceUserAttribute, SourceKey: "email", FixedValue: "fixed", Required: true,
	}}
	full.SignAssertion, full.SignResponse, full.WantAuthnRequestsSigned = true, true, true
	full.AuthnRequestSigningCertificatePEM = "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n"
	full.UpdatedAt = f.Now.Add(time.Second)
	testing_roundtrip.RequireFullyPopulated(t, *full, applicationOwned)
	saveServiceProvider(t, f, full)
	got := findServiceProvider(t, f, f.TenantA, full.EntityID)
	if got == nil {
		t.Fatal("保存した SP を読めない")
	}
	testing_roundtrip.AssertEqual(t, *full, *got, applicationOwned)
	listed, err := f.Providers.ListAll(context.Background(), f.TenantA)
	if err != nil || len(listed) != 1 {
		t.Fatalf("ListAll = (%+v, %v)", listed, err)
	}
	testing_roundtrip.AssertEqual(t, *full, *listed[0], applicationOwned)
	create := func(sp *samldomain.SamlServiceProvider) error { return f.Providers.Create(context.Background(), sp) }
	load := func() (*samldomain.SamlServiceProvider, error) {
		return findServiceProvider(t, f, f.TenantA, full.EntityID), nil
	}
	testing_invariants.RequireRejected(t, *full, create, load)
	testing_invariants.RequireRejected(t, *full, func(sp *samldomain.SamlServiceProvider) error {
		return replaceServiceProvider(f, full.EntityID, sp)
	}, load)
	testing_invariants.RequireUpdateLocksRow(t, func(during func()) error {
		_, err := f.Providers.Update(context.Background(), f.TenantA, full.EntityID, func(*samldomain.SamlServiceProvider) error { during(); return nil })
		return err
	})
	recreated := newServiceProvider(f, f.TenantA, full.EntityID)
	recreated.DisplayName = "Recreated"
	testing_invariants.RequireCreateKeepsExisting(t, recreated, func(sp *samldomain.SamlServiceProvider) error {
		err := create(sp)
		if !errors.Is(err, samlports.ErrServiceProviderAlreadyRegistered) {
			t.Errorf("登録済みの entityID の Create = %v, want ErrServiceProviderAlreadyRegistered", err)
		}
		return err
	}, load)
}

// serviceProviderUpdate は、更新が登録を置き換え、外した項目を空で読み戻すことを確かめる。
//
//spec:covers REQ-SAML-005: SP の更新は登録を置き換え、外した SLO と署名の要否を空で読み戻すこと。
func serviceProviderUpdate(t *testing.T, f ServiceProviderFixture) {
	t.Helper()
	sp := newServiceProvider(f, f.TenantA, "urn:sp:update")
	sp.SLOURL, sp.SignAssertion = "https://sp.example.com/slo", true
	saveServiceProvider(t, f, sp)
	changed := *sp
	changed.DisplayName, changed.SLOURL, changed.SignAssertion = "Changed", "", false
	changed.ACSURLs = []string{"https://sp.example.com/new-acs"}
	changed.UpdatedAt = f.Now.Add(time.Hour)
	if err := replaceServiceProvider(f, sp.EntityID, &changed); err != nil {
		t.Fatalf("Update: %v", err)
	}
	if missing, err := f.Providers.Update(context.Background(), f.TenantA, "urn:sp:missing", func(*samldomain.SamlServiceProvider) error {
		t.Error("存在しない SP の Update が change を呼んだ")
		return nil
	}); err != nil || missing != nil {
		t.Fatalf("存在しない SP の Update = (%+v, %v)", missing, err)
	}
	got := findServiceProvider(t, f, f.TenantA, sp.EntityID)
	if got == nil {
		t.Fatal("更新した SP を読めない")
	}
	testing_roundtrip.AssertEqual(t, changed, *got, applicationOwned)
}

// serviceProviderListAndTenant は、一覧がテナントの SP を entityID の昇順で返し、別のテナントの SP を返さないことを
// 確かめる。
//
//spec:covers REQ-SAML-005, REQ-SAML-007: 一覧はテナントの SP を entityID の昇順で返し、別のテナントの SP は一覧にも entityID の検索にも現れないこと。
func serviceProviderListAndTenant(t *testing.T, f ServiceProviderFixture) {
	t.Helper()
	for _, entityID := range []string{"urn:sp:c", "urn:sp:a", "urn:sp:b"} {
		saveServiceProvider(t, f, newServiceProvider(f, f.TenantA, entityID))
	}
	saveServiceProvider(t, f, newServiceProvider(f, f.TenantB, "urn:sp:other"))
	listed, err := f.Providers.ListAll(context.Background(), f.TenantA)
	if err != nil {
		t.Fatalf("ListAll: %v", err)
	}
	ids := make([]string, 0, len(listed))
	for _, sp := range listed {
		ids = append(ids, sp.EntityID)
	}
	if !slices.Equal(ids, []string{"urn:sp:a", "urn:sp:b", "urn:sp:c"}) {
		t.Fatalf("ListAll の entityID = %v、昇順の 3 件のはず", ids)
	}
	if got := findServiceProvider(t, f, f.TenantA, "urn:sp:other"); got != nil {
		t.Fatalf("別のテナントの SP を引けた: %+v", got)
	}
	if got := findServiceProvider(t, f, f.TenantB, "urn:sp:a"); got != nil {
		t.Fatalf("別のテナントから SP を引けた: %+v", got)
	}
}

// serviceProviderDelete は、削除が指定したテナントの SP だけを消し、何度呼んでも成功することを確かめる。
//
//spec:covers REQ-SAML-005: 削除は指定したテナントの SP だけを消し、別のテナントを指定した削除は SP に届かず、二度目の削除も成功すること。
func serviceProviderDelete(t *testing.T, f ServiceProviderFixture) {
	t.Helper()
	ctx := context.Background()
	sp := newServiceProvider(f, f.TenantA, "urn:sp:delete")
	saveServiceProvider(t, f, sp)
	if err := f.Providers.Delete(ctx, f.TenantB, sp.EntityID); err != nil {
		t.Fatalf("別のテナントの Delete: %v", err)
	}
	if got := findServiceProvider(t, f, f.TenantA, sp.EntityID); got == nil {
		t.Fatal("別のテナントの Delete で SP が消えた")
	}
	for range 2 {
		if err := f.Providers.Delete(ctx, f.TenantA, sp.EntityID); err != nil {
			t.Fatalf("Delete: %v", err)
		}
	}
	if got := findServiceProvider(t, f, f.TenantA, sp.EntityID); got != nil {
		t.Fatalf("削除した SP が残る: %+v", got)
	}
}
