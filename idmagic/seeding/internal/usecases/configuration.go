package usecases

import (
	"context"
	"fmt"
	"reflect"
	"time"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
	seedingdomain "github.com/ambi/idmagic/idmagic/seeding/domain"
	"github.com/ambi/idmagic/idmagic/shared/clock"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// TenantLookup は configuration の書き込み先と書き出し元のテナントを照会する。存在しなければ (nil, nil)。
type TenantLookup interface {
	FindByRealm(ctx context.Context, realm string) (*tenancydomain.Tenant, error)
	FindByID(ctx context.Context, id string) (*tenancydomain.Tenant, error)
}

// ResolveConfigurationTarget は realm を書き込み先のテナントの ID へ解決し (REQ-SEEDING-011)、
// 書き出し元と同じ DB の別のテナントへの適用を拒否する (REQ-SEEDING-013)。シークレットの解決より前に呼ぶ。
func ResolveConfigurationTarget(ctx context.Context, request seedingdomain.Request, manifest seedingdomain.Manifest, tenants TenantLookup) (seedingdomain.Request, error) {
	if request.Profile != seedingdomain.ProfileConfiguration {
		return request, nil
	}
	if tenants == nil {
		return request, fmt.Errorf("seed tenant lookup is not configured")
	}
	target, err := tenants.FindByRealm(ctx, request.TenantRealm)
	if err != nil {
		return request, err
	}
	if target == nil {
		return request, fmt.Errorf("seed tenant realm %q does not exist", request.TenantRealm)
	}
	request.TenantID = target.ID
	if manifest.Source == nil || manifest.Source.TenantID == target.ID {
		return request, nil
	}
	source, err := tenants.FindByID(ctx, manifest.Source.TenantID)
	if err != nil {
		return request, err
	}
	if source != nil {
		return request, fmt.Errorf("seed manifest was exported from realm %q in this database; applying it to realm %q would reuse its identifiers", source.Realm, target.Realm)
	}
	return request, nil
}

// configurationOperations は application の要素ごとに、連携先、Application の順で計画し、適用する (REQ-SEEDING-012)。
func (c *seedContributor) configurationOperations(ctx context.Context, request seedingdomain.Request, apply bool) ([]seedingdomain.Operation, error) {
	if request.TenantID == "" {
		return nil, fmt.Errorf("configuration seed target tenant is not resolved")
	}
	now := clock.Now()
	operations := &resourceOperations{apply: apply}
	for _, resource := range c.manifest.Manifest.Resources {
		seed := *resource.Application
		secret := c.manifest.Secret(resource.LogicalKey, seedingdomain.ClientSecretName)
		if err := c.ensureBinding(ctx, request.TenantID, seed, secret, now, operations); err != nil {
			return operations.items, err
		}
		existing, err := c.deps.Applications.FindByID(ctx, request.TenantID, seed.ID)
		if err != nil {
			return operations.items, err
		}
		if err := operations.ensure(seedingdomain.ApplicationLogicalKey(seed.ID), existing != nil, existing != nil && seed.MatchesApplication(existing), func() error {
			return c.commands.CreateApplication(ctx, seed.Application(request.TenantID, now))
		}); err != nil {
			return operations.items, err
		}
	}
	return operations.items, nil
}

// ensureBinding は連携先を比べる。保存済みの値と要素の値を同じ変換に通し、保存先による表し方の違いを消してから比べる。
// ほかの Application に属する連携先は、構成が同じでも競合とする。
func (c *seedContributor) ensureBinding(ctx context.Context, tenantID string, seed seedingdomain.ApplicationSeed, secret string, now time.Time, operations *resourceOperations) error {
	key := seed.BindingLogicalKey()
	belongs := func(applicationID string) bool { return applicationID == "" || applicationID == seed.ID }
	switch {
	case seed.OIDC != nil:
		var secretHash *string
		if seed.RequiresClientSecret() {
			hash := oauthdomain.HashClientSecret(secret)
			secretHash = &hash
		}
		desired := seed.OIDC.Client(tenantID, secretHash, now)
		existing, err := c.deps.ClientRepo.FindByID(ctx, tenantID, desired.ClientID)
		if err != nil {
			return err
		}
		same := false
		if existing != nil {
			same = belongs(existing.ApplicationID) && reflect.DeepEqual(seedingdomain.OIDCClientSeedFrom(existing), seedingdomain.OIDCClientSeedFrom(desired))
			if same && seed.RequiresClientSecret() {
				credentials, err := c.deps.ClientRepo.ListClientSecretCredentials(ctx, existing.ClientID)
				if err != nil {
					return err
				}
				same = existing.AcceptsClientSecret(credentials, secret, now)
			}
		}
		return operations.ensure(key, existing != nil, same, func() error { return c.commands.CreateClient(ctx, desired) })
	case seed.SAML != nil:
		desired := seed.SAML.ServiceProvider(tenantID, now)
		existing, err := c.deps.SPRepo.FindByEntityID(ctx, tenantID, desired.EntityID)
		if err != nil {
			return err
		}
		same := existing != nil && belongs(existing.ApplicationID) &&
			reflect.DeepEqual(seedingdomain.SAMLServiceProviderSeedFrom(existing), seedingdomain.SAMLServiceProviderSeedFrom(desired))
		return operations.ensure(key, existing != nil, same, func() error { return c.commands.CreateServiceProvider(ctx, desired) })
	case seed.WsFed != nil:
		desired := seed.WsFed.RelyingParty(tenantID, now)
		existing, err := c.deps.RPRepo.FindByWtrealm(ctx, tenantID, desired.Wtrealm)
		if err != nil {
			return err
		}
		same := existing != nil && existing.UsernameTokenIdentifier == nil && belongs(existing.ApplicationID) &&
			reflect.DeepEqual(seedingdomain.WsFedRelyingPartySeedFrom(existing), seedingdomain.WsFedRelyingPartySeedFrom(desired))
		return operations.ensure(key, existing != nil, same, func() error { return c.commands.CreateRelyingParty(ctx, desired) })
	}
	return nil
}
