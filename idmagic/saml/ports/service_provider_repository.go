// Package ports は Saml モジュールの永続境界 (port) を定義する。
package ports

import (
	"context"

	samldomain "github.com/ambi/idmagic/idmagic/saml/domain"
)

// SamlServiceProviderRepository は SAML 2.0 service provider 登録の永続境界。
// entityID で識別し、許可 ACS・audience・NameID format・claim policy を保持する。
type SamlServiceProviderRepository interface {
	// FindByEntityID は entityID に一致する SP を返す。存在しなければ (nil, nil)。
	FindByEntityID(ctx context.Context, tenantID, entityID string) (*samldomain.SamlServiceProvider, error)
	// ListAll はテナント内の SP を entityID 昇順で返す。
	ListAll(ctx context.Context, tenantID string) ([]*samldomain.SamlServiceProvider, error)
	// Create は新しい SP を保存する。同じ entityID の SP があれば ErrServiceProviderAlreadyRegistered を返し、
	// その SP を変えない。
	Create(ctx context.Context, sp *samldomain.SamlServiceProvider) error
	// Update は行を固定して読み直し、change をその最新の値に当てて保存し、保存した SP を返す。行がなければ
	// change を呼ばずに nil を返す。Application への所属は書かない。
	Update(ctx context.Context, tenantID, entityID string, change func(*samldomain.SamlServiceProvider) error) (*samldomain.SamlServiceProvider, error)
	// Delete は entityID に一致する SP を削除する (冪等)。
	Delete(ctx context.Context, tenantID, entityID string) error
	// DeleteUnowned は Application に属さない SP だけを削除し、属する SP が残っていれば true を返す。
	DeleteUnowned(ctx context.Context, tenantID, entityID string) (owned bool, err error)
}
