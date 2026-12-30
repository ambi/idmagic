package db_postgres

import (
	"context"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
)

// Mutate は、公開の操作が共有する行の固定と読み直しを、テストから直接確かめるために公開する。
func (s *AuthorizationRequestStore) Mutate(ctx context.Context, id string, change func(*oauthdomain.AuthorizationRequest) error) error {
	return s.mutate(ctx, id, change)
}
