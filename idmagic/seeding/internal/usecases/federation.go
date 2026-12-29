package usecases

import (
	"context"
	"reflect"
	"time"

	claimdomain "github.com/ambi/idmagic/idmagic/claimmapping/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
	samlports "github.com/ambi/idmagic/idmagic/saml/ports"
	seedingdomain "github.com/ambi/idmagic/idmagic/seeding/domain"
	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"
)

// seedWsFedRelyingParty は WS-Federation passive のデモ用 relying party を投入する。
func SeedWsFedRelyingParty(ctx context.Context, repo wsfedports.WsFedRelyingPartyRepository, seed seedingdomain.DevelopmentDemoSeed, operations *resourceOperations, commands ResourceCommands) error {
	now := clock.Now()
	rp := &wsfeddomain.WsFedRelyingParty{
		TenantID:    tenancydomain.DefaultTenantID,
		Wtrealm:     seed.WsFedRealm,
		DisplayName: seed.WsFedDisplayName,
		ReplyURLs:   seed.WsFedReplyURLs,
		ClaimPolicy: claimdomain.ClaimMappingPolicy{
			NameID: claimdomain.NameIdConfiguration{
				Format:          "urn:oasis:names:tc:SAML:2.0:nameid-format:persistent",
				SourceAttribute: "user_id",
			},
			Rules: []claimdomain.ClaimMappingRule{
				{ClaimType: "http://schemas.xmlsoap.org/claims/UPN", Source: claimdomain.ClaimSourceUserAttribute, SourceKey: "preferred_username", Required: true},
				{ClaimType: "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress", Source: claimdomain.ClaimSourceUserAttribute, SourceKey: "email"},
			},
		},
		CreatedAt: now,
	}
	existing, err := repo.FindByWtrealm(ctx, rp.TenantID, rp.Wtrealm)
	if err != nil {
		return err
	}
	return operations.ensure("wsfed-rp:"+rp.Wtrealm, existing != nil, existing != nil && sameWsFedRelyingParty(existing, rp), func() error {
		return commands.CreateRelyingParty(ctx, rp)
	})
}

// seedSamlServiceProvider は SAML 2.0 Web Browser SSO のデモ用 service provider を投入する。
func SeedSamlServiceProvider(ctx context.Context, repo samlports.SamlServiceProviderRepository, seed seedingdomain.DevelopmentDemoSeed, operations *resourceOperations, commands ResourceCommands) error {
	now := clock.Now()
	sp := &samldomain.SamlServiceProvider{
		TenantID:     tenancydomain.DefaultTenantID,
		IDPProfileID: samldomain.DefaultIDPProfileID,
		EntityID:     seed.SamlEntityID,
		DisplayName:  seed.SamlDisplayName,
		ACSURLs:      seed.SamlACSURLs,
		ClaimPolicy: claimdomain.ClaimMappingPolicy{
			NameID: claimdomain.NameIdConfiguration{
				Format:          samldomain.SamlNameIDFormatPersistent,
				SourceAttribute: "user_id",
			},
			Rules: []claimdomain.ClaimMappingRule{
				{ClaimType: "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/emailaddress", Source: claimdomain.ClaimSourceUserAttribute, SourceKey: "email"},
				{ClaimType: "http://schemas.xmlsoap.org/ws/2005/05/identity/claims/name", Source: claimdomain.ClaimSourceUserAttribute, SourceKey: "preferred_username", Required: true},
			},
		},
		SignAssertion: true,
		CreatedAt:     now,
	}
	existing, err := repo.FindByEntityID(ctx, sp.TenantID, sp.EntityID)
	if err != nil {
		return err
	}
	return operations.ensure("saml-sp:"+sp.EntityID, existing != nil, existing != nil && sameSamlServiceProvider(existing, sp), func() error {
		return commands.CreateServiceProvider(ctx, sp)
	})
}

func sameWsFedRelyingParty(actual, desired *wsfeddomain.WsFedRelyingParty) bool {
	left, right := *actual, *desired
	// カタログへの所属は Application の保存が管理し、RP の seed の項目には含めない。
	left.ApplicationID, right.ApplicationID = "", ""
	left.CreatedAt, right.CreatedAt = time.Time{}, time.Time{}
	left.UpdatedAt, right.UpdatedAt = time.Time{}, time.Time{}
	return reflect.DeepEqual(left, right)
}

func sameSamlServiceProvider(actual, desired *samldomain.SamlServiceProvider) bool {
	left, right := *actual, *desired
	left.ApplicationID, right.ApplicationID = "", ""
	left.CreatedAt, right.CreatedAt = time.Time{}, time.Time{}
	left.UpdatedAt, right.UpdatedAt = time.Time{}, time.Time{}
	return reflect.DeepEqual(left, right)
}
