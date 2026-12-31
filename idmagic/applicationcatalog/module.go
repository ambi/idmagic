// Package applicationcatalog は Application と各プロトコルの管理とポータルを編成する。
package applicationcatalog

import (
	"context"

	appports "github.com/ambi/idmagic/idmagic/application/ports"
	cataloghttp "github.com/ambi/idmagic/idmagic/applicationcatalog/internal/handlers_http"
	clientports "github.com/ambi/idmagic/idmagic/oauth2/client/ports"
	"github.com/ambi/idmagic/idmagic/shared/spec"
	"github.com/jackc/pgx/v5"
	"github.com/labstack/echo/v5"
)

type Dependencies = cataloghttp.Deps

// OIDCSettingsTransaction は、Application が開始する Tx にクライアントの更新を参加させ、一つに確定する
// 操作を組み立てる。begin は Application が、clientsInTx は OAuth2 が公開し、組み立て地点が渡す。
func OIDCSettingsTransaction(
	begin func(ctx context.Context, run func(pgx.Tx, appports.ApplicationRepository) error) error,
	clientsInTx func(tx pgx.Tx, emit func(spec.DomainEvent)) (clientports.ClientAdministration, clientports.OAuth2ClientRepository),
) cataloghttp.OIDCSettingsTransaction {
	return func(ctx context.Context, emit func(spec.DomainEvent), run func(cataloghttp.OIDCSettingsOwners) error) error {
		return begin(ctx, func(tx pgx.Tx, applications appports.ApplicationRepository) error {
			clients, clientRepo := clientsInTx(tx, emit)
			return run(cataloghttp.OIDCSettingsOwners{Applications: applications, Clients: clients, ClientRepo: clientRepo})
		})
	}
}

// Register は解決済みのテナントのグループへ管理とポータルの経路を登録する。
func Register(g *echo.Group, deps Dependencies) {
	cataloghttp.RegisterRoutes(g, deps)
}
