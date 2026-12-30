package ports

import (
	"context"
	"slices"
	"strings"

	tenancydomain "github.com/ambi/idmagic/idmagic/tenancy/domain"
)

// TenantPage はテナント一覧 (id の昇順) のキーセットの窓。
type TenantPage struct {
	// AfterID は基準点のテナント ID。空なら先頭から読む。Backward が立つときは
	// 基準点より小さい側 (前のページ) を読む。常に id の昇順で返る。
	AfterID  string
	Backward bool
	// Limit は先読みを含む最大行数 (呼び出し側が表示件数 + 1 を渡す)。
	Limit int
}

type TenantRepository interface {
	FindByID(ctx context.Context, id string) (*tenancydomain.Tenant, error)
	FindByRealm(ctx context.Context, realm string) (*tenancydomain.Tenant, error)
	FindAll(ctx context.Context) ([]*tenancydomain.Tenant, error)
	ListPage(ctx context.Context, page TenantPage) ([]*tenancydomain.Tenant, error)
	// Create は新しいテナントを保存する。同じ ID か realm のテナントがあれば失敗し、それを変えない。
	Create(ctx context.Context, tenant *tenancydomain.Tenant) error
	// Update は行を固定して読み直し、change の結果を保存して読み戻す。行がなければ change を呼ばずに nil を返す。
	Update(ctx context.Context, id string, change func(*tenancydomain.Tenant) (*tenancydomain.Tenant, error)) (*tenancydomain.Tenant, error)
	// Discard は、作成の途中で失敗したテナントを取り消す。テナントの削除の操作には使わない。
	Discard(ctx context.Context, id string) error
}

// PageTenants は id の昇順に並んだ全件からキーセットの窓を切る。永続化層を持たない
// 実装 (メモリやテストの代替) が SQL と同じ境界の意味を共有するための共通処理である。
// 入力は id の昇順に並んでいること。先読みの行は順方向なら末尾、前のページなら先頭に残す。
func PageTenants(sorted []*tenancydomain.Tenant, page TenantPage) []*tenancydomain.Tenant {
	var out []*tenancydomain.Tenant
	for _, tenant := range sorted {
		if page.Backward {
			if page.AfterID == "" || tenant.ID >= page.AfterID {
				continue
			}
		} else if tenant.ID <= page.AfterID {
			continue
		}
		out = append(out, tenant)
	}
	if page.Limit <= 0 || len(out) <= page.Limit {
		return out
	}
	if page.Backward {
		return out[len(out)-page.Limit:]
	}
	return out[:page.Limit]
}

// SortTenantsByID は PageTenants が要求する id の昇順へ並べ替える。
func SortTenantsByID(tenants []*tenancydomain.Tenant) {
	slices.SortFunc(tenants, func(a, b *tenancydomain.Tenant) int { return strings.Compare(a.ID, b.ID) })
}
