package wsfederation

import (
	"context"
	"slices"

	postgres "github.com/ambi/idmagic/backend/shared/storage/db_postgres"
	wsfeddomain "github.com/ambi/idmagic/backend/wsfederation/domain"
	"github.com/ambi/idmagic/backend/wsfederation/internal/db_memory"
	"github.com/ambi/idmagic/backend/wsfederation/internal/db_postgres"
	wsfedhttp "github.com/ambi/idmagic/backend/wsfederation/internal/handlers_http"
	"github.com/ambi/idmagic/backend/wsfederation/internal/realm_http"
	wsfedports "github.com/ambi/idmagic/backend/wsfederation/ports"
	"github.com/jackc/pgx/v5"
)

type (
	Sessions       = wsfedhttp.Sessions
	SessionRevoker = wsfedhttp.SessionRevoker
)

// DefaultEntraRealmDiscoveryURL は、Microsoft の商用クラウドのレルム探索である。
const DefaultEntraRealmDiscoveryURL = realm_http.DefaultURL

// NewEntraRealmDiscovery は、運用者が設定した URL から Microsoft のレルム探索を作る。通信はしない。
// https に限り、試験のために loopback の http だけを許す。
func NewEntraRealmDiscovery(rawURL string) (wsfedports.EntraRealmDiscovery, error) {
	discovery, err := realm_http.New(rawURL)
	if err != nil {
		return nil, err
	}
	return discovery, nil
}

// NewMemoryModule は WsFederation が所有する RP と Entra の観測記録の保存先をメモリで作る。
func NewMemoryModule() Module {
	return Module{RPRepo: db_memory.NewWsFedRelyingPartyRepository(), ObservationRepo: db_memory.NewEntraFederationObservationRepository()}
}

// WithMemoryEntraApplicationDeletion はメモリ構成で最後のドメインとアプリを一緒に扱う。
func (m Module) WithMemoryEntraApplicationDeletion(deleteApplication func(context.Context, string, string) error) Module {
	repo, ok := m.RPRepo.(*db_memory.WsFedRelyingPartyRepository)
	if !ok {
		panic("wsfederation: memory deletion requires a memory repository")
	}
	repo.DeleteEntraApplication = deleteApplication
	return m
}

// WithMemoryEntraDomains は RP の排他処理の中で、Microsoft 365 の関連付けを確定する。
func (m Module) WithMemoryEntraDomains(ctx context.Context, tenantID string, register func([]string, string) (string, error)) (string, error) {
	var applicationID string
	err := m.RPRepo.Update(ctx, tenantID, wsfeddomain.EntraRealm, func(rp *wsfeddomain.WsFedRelyingParty) (wsfedports.RelyingPartyOutcome, error) {
		if rp == nil || rp.EntraProfile == nil {
			_, err := register(nil, "")
			return wsfedports.RelyingPartyUnchanged, err
		}
		domains := make([]string, 0, len(rp.EntraProfile.Domains))
		for _, domain := range rp.EntraProfile.Domains {
			domains = append(domains, domain.Domain)
		}
		slices.Sort(domains)
		id, err := register(domains, rp.ApplicationID)
		if err != nil || id == "" || id == rp.ApplicationID {
			applicationID = id
			return wsfedports.RelyingPartyUnchanged, err
		}
		applicationID = id
		rp.ApplicationID = id
		return wsfedports.RelyingPartySaved, nil
	})
	return applicationID, err
}

// NewPostgresModule は WsFederation が所有する RP と Entra の観測記録の保存先を PostgreSQL で作る。
func NewPostgresModule(pool postgres.DB) Module {
	return Module{
		RPRepo:          &db_postgres.WsFedRelyingPartyRepository{Pool: pool},
		ObservationRepo: &db_postgres.EntraFederationObservationRepository{Pool: pool},
	}
}

// WithPostgresEntraApplicationDeletion は RP とアプリを一緒に削除する保存操作を設定する。
func (m Module) WithPostgresEntraApplicationDeletion(pool postgres.DB, deleteApplication func(context.Context, pgx.Tx, string, string) error) Module {
	m.RPRepo = &db_postgres.WsFedRelyingPartyRepository{Pool: pool, DeleteEntraApplication: deleteApplication}
	return m
}
