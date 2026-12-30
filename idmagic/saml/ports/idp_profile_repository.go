package ports

import (
	"context"
	"time"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
)

type SamlIdentityProviderProfileRepository interface {
	// EnsureDefaultIDPProfile は既定のプロファイルを返す。なければ now に作成したものとして作る。
	EnsureDefaultIDPProfile(ctx context.Context, tenantID string, now time.Time) (*samldomain.SamlIdentityProviderProfile, error)
	FindIDPProfileByID(ctx context.Context, tenantID, profileID string) (*samldomain.SamlIdentityProviderProfile, error)
	// ListIDPProfilesByTenant は既定のプロファイルを EnsureDefaultIDPProfile と同じく now で補って返す。
	ListIDPProfilesByTenant(ctx context.Context, tenantID string, now time.Time) ([]*samldomain.SamlIdentityProviderProfile, error)
	// CreateIDPProfile は新しいプロファイルを保存する。同じ ID のプロファイルがあれば失敗し、それを変えない。
	// 作成の時刻は profile.CreatedAt で、ゼロなら profile.UpdatedAt である。
	CreateIDPProfile(ctx context.Context, profile *samldomain.SamlIdentityProviderProfile) error
	// UpdateIDPProfile は行を固定して読み直し、change をその最新の値に当て、束ねる SP の数の規則を満たせば
	// 保存して返す。行がなければ change を呼ばずに nil を返す。既定のプロファイルは ErrDefaultIDPProfile で拒否する。
	UpdateIDPProfile(ctx context.Context, tenantID, profileID string, change func(*samldomain.SamlIdentityProviderProfile)) (*samldomain.SamlIdentityProviderProfile, error)
	DeleteIDPProfile(ctx context.Context, tenantID, profileID string) error
}
