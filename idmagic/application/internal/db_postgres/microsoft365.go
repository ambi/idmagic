package db_postgres

import (
	"context"
	"errors"

	appdomain "github.com/ambi/idmagic/idmagic/application/domain"
	sharedpg "github.com/ambi/idmagic/idmagic/shared/storage/db_postgres"
	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
	"github.com/jackc/pgx/v5"
)

// RegisterMicrosoft365 は、アプリ、WsFederation が所有する Entra ID の連携、初期割り当て、使用量を一つの
// 確定で作る。連携の作成が同じ Entra のテナントで拒否されれば、何も残さずにそのエラーを返す。
func (r *ApplicationRepository) RegisterMicrosoft365(ctx context.Context, app *appdomain.Application, entraTenantID string, assignments []*appdomain.ApplicationAssignment) error {
	if r.ProtocolLinkers.CreateEntra == nil || r.ProtocolLinkers.QuotaInTx == nil {
		return errors.New("missing participants for Microsoft 365 registration")
	}
	_, err := sharedpg.InTransaction(ctx, r.Pool, func(tx pgx.Tx) (struct{}, error) {
		quota := r.ProtocolLinkers.QuotaInTx(tx)
		if err := quota.CheckAndIncrement(ctx, app.TenantID, tenancydomain.ResourceApplications, 1); err != nil {
			return struct{}{}, err
		}
		if err := insertApplication(ctx, New(tx), app); err != nil {
			return struct{}{}, err
		}
		if err := r.ProtocolLinkers.CreateEntra(ctx, tx, app.TenantID, app.ID, entraTenantID); err != nil {
			return struct{}{}, err
		}
		assignmentRepo := ApplicationAssignmentRepository{Pool: sharedpg.BindTransaction(tx)}
		for _, assignment := range assignments {
			if err := assignmentRepo.Replace(ctx, assignment); err != nil {
				return struct{}{}, err
			}
		}
		return struct{}{}, nil
	})
	return err
}
