// Package testing_detailtypes は、テストで認可詳細タイプを差し替えるテストダブルを提供する。
// 本番は組み込みの定義を使い、このポートに保存先はない。
package testing_detailtypes

import (
	"context"
	"slices"
	"strings"

	oauthdomain "github.com/ambi/idmagic/idmagic/oauth2/domain"
)

// Repository は、テストが置いた認可詳細タイプを返す。並行に書き換えるテストには使わない。
type Repository struct {
	types []*oauthdomain.AuthorizationDetailType
}

// Seed は認可詳細タイプを置く。同じテナントと type の定義は置き換える。
func (r *Repository) Seed(t *oauthdomain.AuthorizationDetailType) {
	_ = r.Save(context.Background(), t)
}

func (r *Repository) ListAll(_ context.Context, tenantID string) ([]*oauthdomain.AuthorizationDetailType, error) {
	out := make([]*oauthdomain.AuthorizationDetailType, 0)
	for _, t := range r.types {
		if t.TenantID == tenantID {
			out = append(out, clone(t))
		}
	}
	slices.SortFunc(out, func(a, b *oauthdomain.AuthorizationDetailType) int { return strings.Compare(a.Type, b.Type) })
	return out, nil
}

func (r *Repository) FindByType(_ context.Context, tenantID, detailType string) (*oauthdomain.AuthorizationDetailType, error) {
	for _, t := range r.types {
		if t.TenantID == tenantID && t.Type == detailType {
			return clone(t), nil
		}
	}
	return nil, nil //nolint:nilnil // 契約: 見つからない場合は (nil, nil)。
}

func (r *Repository) Save(ctx context.Context, t *oauthdomain.AuthorizationDetailType) error {
	_ = r.Delete(ctx, t.TenantID, t.Type)
	r.types = append(r.types, clone(t))
	return nil
}

func (r *Repository) Delete(_ context.Context, tenantID, detailType string) error {
	r.types = slices.DeleteFunc(r.types, func(t *oauthdomain.AuthorizationDetailType) bool {
		return t.TenantID == tenantID && t.Type == detailType
	})
	return nil
}

func clone(t *oauthdomain.AuthorizationDetailType) *oauthdomain.AuthorizationDetailType {
	cloned := *t
	cloned.Schema.Rules = slices.Clone(t.Schema.Rules)
	for i := range cloned.Schema.Rules {
		cloned.Schema.Rules[i].Allowed = slices.Clone(t.Schema.Rules[i].Allowed)
	}
	return &cloned
}
