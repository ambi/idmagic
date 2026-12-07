package usecases

import (
	"context"
	"fmt"

	appdomain "github.com/ambi/idmagic/backend/application/domain"
	appports "github.com/ambi/idmagic/backend/application/ports"
	oauthports "github.com/ambi/idmagic/backend/oauth2/ports"
	samlports "github.com/ambi/idmagic/backend/saml/ports"
	seedingdomain "github.com/ambi/idmagic/backend/seeding/domain"
	wsfedports "github.com/ambi/idmagic/backend/wsfederation/ports"
)

// ExportDependencies は書き出しに使う所有者の照会である。書き出しは書き込まない。
type ExportDependencies struct {
	Tenants      TenantLookup
	Applications appports.ApplicationRepository
	ClientRepo   oauthports.OAuth2ClientRepository
	SPRepo       samlports.SamlServiceProviderRepository
	RPRepo       wsfedports.WsFedRelyingPartyRepository
}

// ExportConfiguration は realm のテナントの Application と連携先を構成マニフェストにする (REQ-SEEDING-014)。
func ExportConfiguration(ctx context.Context, realm string, deps ExportDependencies) (seedingdomain.Manifest, seedingdomain.ExportReport, error) {
	if deps.Tenants == nil || deps.Applications == nil || deps.ClientRepo == nil || deps.SPRepo == nil || deps.RPRepo == nil {
		return seedingdomain.Manifest{}, seedingdomain.ExportReport{}, fmt.Errorf("seed export readers are required")
	}
	tenant, err := deps.Tenants.FindByRealm(ctx, realm)
	if err != nil {
		return seedingdomain.Manifest{}, seedingdomain.ExportReport{}, err
	}
	if tenant == nil {
		return seedingdomain.Manifest{}, seedingdomain.ExportReport{}, fmt.Errorf("seed tenant realm %q does not exist", realm)
	}
	snapshot, err := readConfiguration(ctx, tenant.ID, deps)
	if err != nil {
		return seedingdomain.Manifest{}, seedingdomain.ExportReport{}, err
	}
	snapshot.Source = seedingdomain.ConfigurationSource{TenantID: tenant.ID, Realm: tenant.Realm}
	manifest, report := seedingdomain.ExportConfiguration(snapshot)
	return manifest, report, nil
}

// readConfiguration は Application と、その連携先を読む。連携先がどの Application に属するかは、
// 連携先の application_id ではなく Application の参照から決める。保存先によって連携先の側の値を持たないため。
func readConfiguration(ctx context.Context, tenantID string, deps ExportDependencies) (seedingdomain.ConfigurationSnapshot, error) {
	apps, err := deps.Applications.ListAll(ctx, tenantID)
	if err != nil {
		return seedingdomain.ConfigurationSnapshot{}, err
	}
	bound := map[string]bool{}
	snapshot := seedingdomain.ConfigurationSnapshot{}
	for _, app := range apps {
		current := seedingdomain.ApplicationSnapshot{Application: app}
		if app.Protocol != nil {
			if err := readBinding(ctx, tenantID, app, deps, &current); err != nil {
				return snapshot, err
			}
			bound[seedingdomain.ProtocolLogicalKey(*app.Protocol)] = true
		}
		snapshot.Applications = append(snapshot.Applications, current)
	}
	unbound, err := unboundBindings(ctx, tenantID, deps, bound)
	snapshot.UnboundBindings = unbound
	return snapshot, err
}

func readBinding(ctx context.Context, tenantID string, app *appdomain.Application, deps ExportDependencies, current *seedingdomain.ApplicationSnapshot) error {
	var err error
	switch app.Protocol.Type {
	case appdomain.ApplicationProtocolOIDC:
		current.Client, err = deps.ClientRepo.FindByID(ctx, tenantID, app.Protocol.ClientID)
	case appdomain.ApplicationProtocolSAML:
		current.ServiceProvider, err = deps.SPRepo.FindByEntityID(ctx, tenantID, app.Protocol.EntityID)
	case appdomain.ApplicationProtocolWsFed:
		current.RelyingParty, err = deps.RPRepo.FindByWtrealm(ctx, tenantID, app.Protocol.Wtrealm)
		if err == nil && current.RelyingParty == nil {
			entra, entraErr := deps.RPRepo.FindEntra(ctx, tenantID, app.ID)
			current.Microsoft365, err = entra != nil, entraErr
		}
	}
	return err
}

// unboundBindings は、どの Application も参照しない連携先の論理キーを返す。
// ファーストパーティーのクライアントは bootstrap が作るので報告しない。
func unboundBindings(ctx context.Context, tenantID string, deps ExportDependencies, bound map[string]bool) ([]string, error) {
	var keys []string
	clients, err := deps.ClientRepo.FindAll(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for _, client := range clients {
		key := seedingdomain.OAuth2ClientLogicalKey(client.ClientID)
		if !client.FirstParty && !bound[key] {
			keys = append(keys, key)
		}
	}
	sps, err := deps.SPRepo.ListAll(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for _, sp := range sps {
		if key := seedingdomain.SAMLServiceProviderLogicalKey(sp.EntityID); !bound[key] {
			keys = append(keys, key)
		}
	}
	rps, err := deps.RPRepo.ListAll(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	for _, rp := range rps {
		if key := seedingdomain.WsFedRelyingPartyLogicalKey(rp.Wtrealm); !bound[key] {
			keys = append(keys, key)
		}
	}
	return keys, nil
}
