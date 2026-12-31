package handlers_http

import (
	"context"

	appports "github.com/ambi/idmagic/idmagic/application/ports"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	samlports "github.com/ambi/idmagic/idmagic/saml/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"
)

// Owners は、同じ Tx に束縛した Application、各プロトコルの設定、使用量の操作である。
type Owners struct {
	Applications appports.ApplicationRepository
	Clients      clientports.ClientAdministration
	ClientRepo   clientports.OAuth2ClientRepository
	// RelyingParties と ServiceProviders は、設定の作成にだけ使う。
	RelyingParties   wsfedports.RelyingPartyAdministration
	ServiceProviders samlports.ServiceProviderAdministration
	Quota            tenantports.QuotaRepository
}

// OwnersTransaction は、run が成功したときだけ owners の更新を一つに確定する。emit は確定の前に
// 呼ばれるので、呼び出し側は確定を確かめてから外へ発行する。
type OwnersTransaction func(ctx context.Context, emit func(spec.DomainEvent), run func(Owners) error) error

// createTogether は、run がプロトコルの設定、Application、使用量に書く内容を一つに確定し、その後に
// イベントを発行する。run は渡された Deps だけで書く。別の接続を待つと、接続の枯渇で互いに待ち合う。
func (d Deps) createTogether(ctx context.Context, run func(Deps) error) error {
	var events []spec.DomainEvent
	record := func(event spec.DomainEvent) { events = append(events, event) }
	err := d.WithOwners(ctx, record, func(owners Owners) error {
		bound := d
		bound.ApplicationRepo, bound.Clients, bound.ClientRepo = owners.Applications, owners.Clients, owners.ClientRepo
		bound.RelyingParties, bound.ServiceProviders = owners.RelyingParties, owners.ServiceProviders
		bound.QuotaRepo, bound.Emit = owners.Quota, record
		return run(bound)
	})
	for _, event := range events {
		// 上限による拒否は、何も確定しなかったときにだけ起きる事実なので、取り消した後にも発行する。
		if _, refused := event.(*tenancydomain.QuotaExceeded); err == nil || refused {
			d.Emit(event)
		}
	}
	return err
}
