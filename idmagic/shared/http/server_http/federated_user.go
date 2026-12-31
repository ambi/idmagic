package server_http

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/ambi/idmagic/idmagic/authentication"
	"github.com/ambi/idmagic/idmagic/idmanagement"
	userdomain "github.com/ambi/idmagic/idmagic/idmanagement/user/domain"
	"github.com/ambi/idmagic/idmagic/shared/http/server_http/identitywrites"
)

// federatedUserProvisioner は、外部の IdP で初めてログインした利用者を、routes と同じ依存で User として作り、
// Authentication の関連付けと一つに確定する。
func federatedUserProvisioner(identity idmanagement.Module, routes idmanagement.RouteDeps) authentication.FederatedUserProvisioner {
	return func(
		ctx context.Context, claims authentication.FederatedClaims, now time.Time,
		commit func(create func(pgx.Tx) (*userdomain.User, error)) error,
	) (*userdomain.User, error) {
		in := idmanagement.FederatedUserInput{PreferredUsername: claims.Username, EmailVerified: claims.EmailVerified, Now: now}
		if claims.Email != "" {
			in.Email = &claims.Email
		}
		if claims.Name != "" {
			in.Name = &claims.Name
		}
		var user *userdomain.User
		inTransaction := func(body func(pgx.Tx) error) error {
			return commit(func(tx pgx.Tx) (*userdomain.User, error) {
				err := body(tx)
				return user, err
			})
		}
		err := identitywrites.Commit(identity, routes.QuotaRepo, routes.Emit, inTransaction, func(bound identitywrites.Bound) error {
			d := routes
			d.QuotaRepo, d.AttrSchemaRepo, d.Emit = bound.Quota, bound.Identity.AttrSchemaRepo, bound.Record
			var err error
			user, err = bound.Identity.FederatedUserProvisioner(d)(ctx, in)
			return err
		})
		if err != nil {
			return nil, err
		}
		return user, nil
	}
}
