package wsfederation

import (
	"context"

	wsfeddomain "github.com/ambi/idmagic/idmagic/wsfederation/domain"
	wsfedusecases "github.com/ambi/idmagic/idmagic/wsfederation/internal/usecases"
)

func (m Module) CreateSeedRelyingParty(ctx context.Context, rp *wsfeddomain.WsFedRelyingParty) error {
	return (wsfedusecases.RelyingPartyAdministration{RPRepo: m.RPRepo}).CreateSeed(ctx, rp)
}
