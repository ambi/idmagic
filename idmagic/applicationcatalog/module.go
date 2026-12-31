// Package applicationcatalog は Application と各プロトコルの管理とポータルを編成する。
package applicationcatalog

import (
	"context"

	appports "github.com/ambi/idmagic/idmagic/application/ports"
	cataloghttp "github.com/ambi/idmagic/idmagic/applicationcatalog/internal/handlers_http"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	samlports "github.com/ambi/idmagic/idmagic/saml/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	tenantports "github.com/ambi/idmagic/idmagic/tenancy/ports"
	wsfedports "github.com/ambi/idmagic/idmagic/wsfederation/ports"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
)

type Dependencies = cataloghttp.Deps

// Participants は、Application が開始する Tx に参加する操作である。各所有者が公開し、組み立て地点が渡す。
type Participants struct {
	Clients          func(tx pgx.Tx, emit func(spec.DomainEvent), quota tenantports.QuotaRepository) (clientports.ClientAdministration, clientports.OAuth2ClientRepository)
	RelyingParties   func(pgx.Tx) wsfedports.RelyingPartyAdministration
	ServiceProviders func(pgx.Tx) samlports.ServiceProviderAdministration
	Quota            func(pgx.Tx) tenantports.QuotaRepository
}

// OwnersTransaction は、Application が開始する Tx に participants を参加させ、一つに確定する操作を組み立てる。
func OwnersTransaction(
	begin func(ctx context.Context, run func(pgx.Tx, appports.ApplicationRepository) error) error,
	participants Participants,
) cataloghttp.OwnersTransaction {
	return func(ctx context.Context, emit func(spec.DomainEvent), run func(cataloghttp.Owners) error) error {
		return begin(ctx, func(tx pgx.Tx, applications appports.ApplicationRepository) error {
			quota := participants.Quota(tx)
			clients, clientRepo := participants.Clients(tx, emit, quota)
			return run(cataloghttp.Owners{
				Applications: applications, Clients: clients, ClientRepo: clientRepo,
				RelyingParties: participants.RelyingParties(tx), ServiceProviders: participants.ServiceProviders(tx), Quota: quota,
			})
		})
	}
}

// Register は解決済みのテナントのグループへ管理とポータルの経路を登録する。
func Register(g *echo.Group, deps Dependencies) {
	cataloghttp.RegisterRoutes(g, deps)
}
